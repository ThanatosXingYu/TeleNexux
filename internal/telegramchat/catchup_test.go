package telegramchat

import (
	"context"
	"errors"
	"testing"
)

func TestCollectMessagePagesCatchesUpToCheckpoint(t *testing.T) {
	pages := map[int]MessagePage{
		0: {
			Items:        messageRange(200, 151),
			NextBeforeID: 151,
		},
		151: {
			Items:        messageRange(150, 101),
			NextBeforeID: 101,
		},
		101: {
			Items: messageRange(100, 99),
		},
	}
	var offsets []int
	collection, err := collectMessagePages(
		100,
		50,
		20,
		func(beforeID, _ int) (MessagePage, error) {
			offsets = append(offsets, beforeID)
			return pages[beforeID], nil
		},
	)
	if err != nil {
		t.Fatalf("collectMessagePages() error = %v", err)
	}
	if !collection.Complete || collection.Backlog {
		t.Fatalf("collection completion = complete:%t backlog:%t", collection.Complete, collection.Backlog)
	}
	if collection.NewestID != 200 || collection.OldestID != 99 {
		t.Fatalf("collection range = %d..%d, want 99..200", collection.OldestID, collection.NewestID)
	}
	if len(collection.Items) != 102 {
		t.Fatalf("collection items = %d, want 102", len(collection.Items))
	}
	if len(offsets) != 3 || offsets[0] != 0 || offsets[1] != 151 || offsets[2] != 101 {
		t.Fatalf("history offsets = %v, want [0 151 101]", offsets)
	}
	if collection.Items[0].ID != 99 || collection.Items[len(collection.Items)-1].ID != 200 {
		t.Fatalf("collection was not ordered chronologically")
	}
}

func TestCollectMessagePagesMarksCappedCatchupAsBacklog(t *testing.T) {
	collection, err := collectMessagePages(
		100,
		50,
		1,
		func(beforeID, _ int) (MessagePage, error) {
			if beforeID != 0 {
				t.Fatalf("unexpected second page offset %d", beforeID)
			}
			return MessagePage{
				Items:        messageRange(200, 151),
				NextBeforeID: 151,
			}, nil
		},
	)
	if err != nil {
		t.Fatalf("collectMessagePages() error = %v", err)
	}
	if collection.Complete || !collection.Backlog {
		t.Fatalf("capped collection = complete:%t backlog:%t", collection.Complete, collection.Backlog)
	}
	if collection.PagesRead != 1 || collection.NewestID != 200 || collection.OldestID != 151 {
		t.Fatalf("capped collection = %+v", collection)
	}
}

func TestCollectMessagePagesEstablishesBaselineWithoutIndexingHistory(t *testing.T) {
	collection, err := collectMessagePages(
		0,
		50,
		20,
		func(beforeID, _ int) (MessagePage, error) {
			if beforeID != 0 {
				t.Fatalf("baseline offset = %d, want 0", beforeID)
			}
			return MessagePage{Items: messageRange(300, 251)}, nil
		},
	)
	if err != nil {
		t.Fatalf("collectMessagePages() error = %v", err)
	}
	if !collection.Complete || collection.Backlog || collection.NewestID != 300 {
		t.Fatalf("baseline collection = %+v", collection)
	}
	if len(collection.Items) != 0 {
		t.Fatalf("baseline returned %d historical messages", len(collection.Items))
	}
}

func TestCollectMessagePagesPreservesBacklogOnPaginationFailure(t *testing.T) {
	requests := 0
	collection, err := collectMessagePages(
		100,
		50,
		20,
		func(beforeID, _ int) (MessagePage, error) {
			requests++
			if requests == 1 {
				return MessagePage{
					Items:        messageRange(200, 151),
					NextBeforeID: 151,
				}, nil
			}
			return MessagePage{}, errors.New("Telegram unavailable")
		},
	)
	if err == nil {
		t.Fatal("collectMessagePages() accepted a pagination failure")
	}
	if !collection.Backlog || collection.PagesRead != 1 || collection.NewestID != 200 {
		t.Fatalf("failed collection = %+v", collection)
	}
}

func TestReadIncrementalMessagesFillsMoreThanOnePage(t *testing.T) {
	pages := map[int]MessagePage{
		0:   {Items: messageRange(220, 171)},
		171: {Items: messageRange(170, 121)},
		121: {Items: messageRange(120, 101)},
		101: {Items: messageRange(100, 99)},
	}
	var offsets []int
	page, err := readIncrementalMessages(
		context.Background(),
		MessageQuery{SinceID: 100, Limit: 50},
		func(beforeID, _ int) (MessagePage, error) {
			offsets = append(offsets, beforeID)
			return pages[beforeID], nil
		},
	)
	if err != nil {
		t.Fatalf("readIncrementalMessages() error = %v", err)
	}
	if len(offsets) != 4 || offsets[0] != 0 || offsets[1] != 171 ||
		offsets[2] != 121 || offsets[3] != 101 {
		t.Fatalf("history offsets = %v, want [0 171 121 101]", offsets)
	}
	if page.HasMore || page.NextSinceID != 220 {
		t.Fatalf("incremental page state = %+v", page)
	}
	if len(page.Items) != 120 || page.Items[0].ID != 220 ||
		page.Items[len(page.Items)-1].ID != 101 {
		t.Fatalf("incremental items = %d, first %d, last %d",
			len(page.Items), page.Items[0].ID, page.Items[len(page.Items)-1].ID)
	}
	if len(page.LatestItems) != 50 || page.LatestItems[0].ID != 220 ||
		page.LatestItems[len(page.LatestItems)-1].ID != 171 {
		t.Fatalf("latest authoritative window = %+v", page.LatestItems)
	}
}

func TestReadIncrementalMessagesContinuesFromShortLatestWindow(t *testing.T) {
	var offsets []int
	page, err := readIncrementalMessages(
		context.Background(),
		MessageQuery{SinceID: 100, Limit: 50},
		func(beforeID, _ int) (MessagePage, error) {
			offsets = append(offsets, beforeID)
			switch beforeID {
			case 0:
				return MessagePage{Items: messageRange(150, 136)}, nil
			case 136:
				return MessagePage{Items: messageRange(135, 101)}, nil
			case 101:
				return MessagePage{Items: messageRange(100, 99)}, nil
			default:
				t.Fatalf("unexpected history offset %d", beforeID)
				return MessagePage{}, nil
			}
		},
	)
	if err != nil {
		t.Fatalf("readIncrementalMessages() error = %v", err)
	}
	if len(offsets) != 3 || offsets[0] != 0 || offsets[1] != 136 || offsets[2] != 101 {
		t.Fatalf("history offsets = %v, want [0 136 101]", offsets)
	}
	if len(page.Items) != 50 || page.Items[0].ID != 150 ||
		page.Items[len(page.Items)-1].ID != 101 || page.NextSinceID != 150 {
		t.Fatalf("incremental page = %+v", page)
	}
}

func TestReadIncrementalMessagesFiltersIgnoredMinID(t *testing.T) {
	page, err := readIncrementalMessages(
		context.Background(),
		MessageQuery{SinceID: 100, Limit: 50},
		func(_, _ int) (MessagePage, error) {
			return MessagePage{Items: messageRange(104, 96)}, nil
		},
	)
	if err != nil {
		t.Fatalf("readIncrementalMessages() error = %v", err)
	}
	if len(page.Items) != 4 || page.Items[0].ID != 104 ||
		page.Items[len(page.Items)-1].ID != 101 {
		t.Fatalf("incremental items = %+v, want IDs 104..101", page.Items)
	}
	if len(page.LatestItems) != 9 {
		t.Fatalf("latest authoritative window = %+v, want the unfiltered server page", page.LatestItems)
	}
}

func TestReadIncrementalMessagesReturnsContinuationAtPageCap(t *testing.T) {
	requests := 0
	page, err := readIncrementalMessages(
		context.Background(),
		MessageQuery{SinceID: 1, Limit: 1},
		func(_, _ int) (MessagePage, error) {
			requests++
			return MessagePage{Items: []Message{{ID: 1000 - requests}}}, nil
		},
	)
	if err != nil {
		t.Fatalf("readIncrementalMessages() error = %v", err)
	}
	if !page.HasMore || page.NextSinceID <= 1 ||
		page.NextBeforeID <= 1 || requests != maxIncrementalPages {
		t.Fatalf("continuation = %+v after %d requests", page, requests)
	}
}

func messageRange(newest, oldest int) []Message {
	items := make([]Message, 0, newest-oldest+1)
	for id := newest; id >= oldest; id-- {
		items = append(items, Message{ID: id})
	}
	return items
}
