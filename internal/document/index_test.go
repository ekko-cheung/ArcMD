package document

import "testing"

// Compare cached coordinates with the serialized text, not another index.
func assertLeafOffsets(t *testing.T, e *Engine) {
	t.Helper()
	text := e.Doc.PlainText()
	start := 0
	for _, leaf := range e.Doc.Leaves() {
		end := start + len(leaf.Block.Text())
		for _, at := range []int{leaf.Start, leaf.End} {
			got := e.LeafAt(at)
			if got.Block.ID != leaf.Block.ID || got.ByteStart != start || got.ByteEnd != end || got.Start != Len(text[:start]) || got.End != Len(text[:end]) {
				t.Fatalf("stale UTF-16/byte index at %d: %#v", at, got)
			}
		}
		for _, at := range []int{start, end} {
			got := e.LeafAtByte(at)
			if got.Block.ID != leaf.Block.ID || got.ByteStart != start || got.ByteEnd != end {
				t.Fatalf("stale byte lookup at %d: %#v", at, got)
			}
		}
		start = end + 1
	}
}

func TestLeafOffsetsDuringTransactions(t *testing.T) {
	e := textEngine("中文😀")
	assertLeafOffsets(t, e)
	e.Edit(func() {
		e.Replace(0, 0, "👨‍👩‍👧‍👦")
		assertLeafOffsets(t, e)
		e.Insert(Table(2, 2))
		assertLeafOffsets(t, e)
		e.Replace(e.Caret, e.Caret, "e\u0301")
		assertLeafOffsets(t, e)
	})
	assertLeafOffsets(t, e)
	e.Undo()
	assertLeafOffsets(t, e)
	e.Redo()
	assertLeafOffsets(t, e)
}

func TestIndexedTextRangesAndHistory(t *testing.T) {
	e := textEngine("中文😀")
	e.Insert(Table(2, 2))
	e.Insert(Columns())
	e.Insert(NewBlock("code", "line\n👨‍👩‍👧‍👦"))
	check := func() {
		t.Helper()
		text := e.Doc.PlainText()
		n := Len(text)
		if e.TextLength() != n {
			t.Fatal("indexed length changed")
		}
		for a := -1; a <= n+1; a++ {
			for z := a; z <= n+1; z++ {
				want := text[ByteOffset(text, max(0, a)):ByteOffset(text, max(0, z))]
				if got := e.TextRange(a, z); got != want {
					t.Fatalf("range %d:%d: %q / %q", a, z, got, want)
				}
			}
		}
		for _, leaf := range e.Doc.Leaves() {
			got, ok := e.LeafByID(leaf.Block.ID)
			if !ok || got.Start != leaf.Start || got.ByteStart != leaf.ByteStart {
				t.Fatal("ID index changed position")
			}
		}
	}
	check()
	for range 260 {
		e.Replace(1, 1, "x")
	}
	// The bounded undo queue must retain the newest 200 edits in order.
	for range 200 {
		e.Undo()
	}
	if e.CanUndo() {
		t.Fatal("history exceeded its bound")
	}
	check()
	e.Redo()
	check()
	before := e.Doc.PlainText()
	revision, version := e.Revision(), e.Version()
	e.PreviewReplace(0, 1, "候选😀")
	if _, ok := e.TextChangeSince(revision); !ok || e.Version() != version {
		t.Fatal("preedit did not publish an uncommitted text change")
	}
	if before == e.Doc.PlainText() {
		t.Fatal("preedit missing")
	}
	check()
}

func TestDigestWithLeafRunsAndZeroAllocRunsDigest(t *testing.T) {
	e := textEngine("Paragraph zero")
	tbl := Table(2, 2)
	tbl.Children[0].Children[0].Runs = []Run{{Text: "Cell A", Style: Style{Bold: true}}}
	tbl.Children[1].Children[1].Runs = []Run{{Text: "Cell B"}}
	e.Insert(tbl)

	origDigest, err := e.Doc.Digest()
	if err != nil {
		t.Fatal(err)
	}
	paraID := e.Doc.Blocks[0].ID
	cellID := tbl.Children[0].Children[0].ID
	origPara := append([]Run(nil), e.Doc.Blocks[0].Runs...)
	origCell := append([]Run(nil), tbl.Children[0].Children[0].Runs...)

	e.Replace(0, 0, "Edit ")
	cellLeaf, ok := e.LeafByID(cellID)
	if !ok {
		t.Fatal("missing cell leaf")
	}
	e.Replace(cellLeaf.Start, cellLeaf.Start, "Modified ")

	reconstructed, err := e.Doc.DigestWithLeafRuns(map[string][]Run{
		paraID: origPara,
		cellID: origCell,
	})
	if err != nil {
		t.Fatal(err)
	}
	if reconstructed != origDigest {
		t.Fatalf("DigestWithLeafRuns mismatch: got %x, want %x", reconstructed, origDigest)
	}

	// Warm up pool then assert RunsDigest performs 0 heap allocations.
	sampleRuns := []Run{{Text: "Hello **world**", Style: Style{Bold: true, Color: "blue"}}, {Text: " 中文段落😀"}}
	_ = RunsDigest(sampleRuns)
	if allocs := testing.AllocsPerRun(50, func() {
		_ = RunsDigest(sampleRuns)
	}); allocs != 0 {
		t.Fatalf("RunsDigest allocated %.1f times per call, want 0", allocs)
	}
}

func TestEngineBlockByIDAndCellAt(t *testing.T) {
	e := textEngine("Top paragraph")
	topPara := e.Doc.Blocks[0]

	tbl := Table(3, 3)
	tbl.Children[0].Children[0].Runs = []Run{{Text: "H0"}}
	tbl.Children[1].Children[1].Runs = []Run{{Text: "M11"}}
	tbl.Children[1].Children[2].Runs = []Run{{Text: "M12"}}
	e.Insert(tbl)

	cols := Columns()
	nestedTbl := Table(2, 2)
	nestedTbl.Children[1].Children[0].Runs = []Run{{Text: "Nested"}}
	cols.Children[0].Children = append(cols.Children[0].Children, nestedTbl)
	e.Insert(cols)

	coveredCell := tbl.Children[1].Children[2]
	row1 := tbl.Children[1]
	anchorCell := tbl.Children[1].Children[1]

	// Merge (1,1)-(1,2) so coveredCell is excluded from Leaves() yet remains indexable.
	e.MergeCells(tbl.ID, CellRange{Row0: 1, Col0: 1, Row1: 1, Col1: 2})

	checkAll := func(stage string) {
		t.Helper()
		if got := e.BlockByID(""); got != nil {
			t.Fatalf("%s: BlockByID empty = %v, want nil", stage, got)
		}
		if got := e.BlockByID("nonexistent"); got != nil {
			t.Fatalf("%s: BlockByID missing = %v, want nil", stage, got)
		}
		if _, _, _, ok := e.CellAt(""); ok {
			t.Fatalf("%s: CellAt empty returned ok", stage)
		}
		if got := e.BlockByID(topPara.ID); got == nil || got.ID != topPara.ID {
			t.Fatalf("%s: BlockByID topPara mismatch", stage)
		}
		if got := e.BlockByID(tbl.ID); got == nil || got.ID != tbl.ID {
			t.Fatalf("%s: BlockByID table mismatch", stage)
		}
		if got := e.BlockByID(row1.ID); got == nil || got.ID != row1.ID {
			t.Fatalf("%s: BlockByID table row mismatch", stage)
		}
		if got := e.BlockByID(anchorCell.ID); got == nil || got.ID != anchorCell.ID {
			t.Fatalf("%s: BlockByID anchorCell mismatch", stage)
		}
		if got := e.BlockByID(coveredCell.ID); got == nil || got.ID != coveredCell.ID {
			t.Fatalf("%s: BlockByID coveredCell mismatch", stage)
		}
		if got := e.BlockByID(cols.ID); got == nil || got.ID != cols.ID {
			t.Fatalf("%s: BlockByID columns mismatch", stage)
		}
		if got := e.BlockByID(cols.Children[0].ID); got == nil || got.ID != cols.Children[0].ID {
			t.Fatalf("%s: BlockByID column mismatch", stage)
		}
		if got := e.BlockByID(nestedTbl.ID); got == nil || got.ID != nestedTbl.ID {
			t.Fatalf("%s: BlockByID nested table mismatch", stage)
		}
		nestedCell := nestedTbl.Children[1].Children[0]
		if tb, r, c, ok := e.CellAt(nestedCell.ID); !ok || tb == nil || tb.ID != nestedTbl.ID || r != 1 || c != 0 {
			t.Fatalf("%s: CellAt nested = (%v,%d,%d,%v), want (nestedTbl,1,0,true)", stage, tb, r, c, ok)
		}
		if tb, r, c, ok := e.CellAt(coveredCell.ID); !ok || tb == nil || tb.ID != tbl.ID || r != 1 || c != 2 {
			t.Fatalf("%s: CellAt covered = (%v,%d,%d,%v), want (tbl,1,2,true)", stage, tb, r, c, ok)
		}
	}

	checkAll("initial")

	// Text-only edit keeps container/cell indices valid.
	leaf, ok := e.LeafByID(anchorCell.ID)
	if !ok {
		t.Fatal("missing anchorCell leaf")
	}
	e.Replace(leaf.Start, leaf.Start, "Edited ")
	checkAll("after text edit")

	// Structural edit: insert row above row1 and move row, verify coordinates update.
	e.TableInsert(tbl.ID, true, 1)
	if tb, r, c, ok := e.CellAt(anchorCell.ID); !ok || tb != tbl || r != 2 || c != 1 {
		t.Fatalf("after TableInsert: CellAt anchor = (%v,%d,%d,%v), want row 2 col 1", tb, r, c, ok)
	}
	e.MoveTableRow(tbl.ID, 2, 0)
	if tb, r, c, ok := e.CellAt(anchorCell.ID); !ok || tb != tbl || r != 0 || c != 1 {
		t.Fatalf("after MoveTableRow: CellAt anchor = (%v,%d,%d,%v), want row 0 col 1", tb, r, c, ok)
	}
	e.DeleteBlock(cols.ID)
	if got := e.BlockByID(cols.ID); got != nil {
		t.Fatalf("after DeleteBlock: expected cols removed, got %v", got)
	}
	if _, _, _, ok := e.CellAt(nestedTbl.Children[1].Children[0].ID); ok {
		t.Fatal("after DeleteBlock: expected nested table cells removed from CellAt")
	}
	e.Undo()
	e.Undo()
	e.Undo()
	checkAll("after undo")
}
