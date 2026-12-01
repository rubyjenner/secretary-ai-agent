package qamatch

import "testing"

var sample = []Item{
	{ID: "leave", Question: "ลางานต้องแจ้งล่วงหน้ากี่วัน", Answer: "แจ้ง 3 วัน", Keywords: []string{"ลา", "ลาป่วย", "ลากิจ"}},
	{ID: "salary", Question: "เงินเดือนออกวันไหน", Answer: "สิ้นเดือน", Keywords: []string{"เงินเดือน", "โอนเงิน"}},
	{ID: "ot", Question: "ค่าล่วงเวลาคิดอย่างไร", Answer: "1.5 เท่า", Keywords: []string{"โอที", "ล่วงเวลา"}},
	{ID: "uniform", Question: "ขอชุดยูนิฟอร์มใหม่ได้ที่ไหน", Answer: "ฝ่ายบุคคล"},
}

func TestNormalizeStripsPoliteParticlesAndPunctuation(t *testing.T) {
	cases := map[string]string{
		"ลางานต้องแจ้งล่วงหน้ากี่วันคะ": "ลางานต้องแจ้งล่วงหน้ากี่วัน",
		"เงินเดือน ออกวันไหน ครับ?":     "เงินเดือนออกวันไหน",
		"  HELLO, World!  ": "helloworld",
		"ค่ะ":               "ค่ะ", // a lone particle is the message itself, never emptied
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExact(t *testing.T) {
	r := Match("ลางานต้องแจ้งล่วงหน้ากี่วันคะ", sample)
	if r.Kind != Exact || r.Best.ID != "leave" {
		t.Fatalf("got %+v", r)
	}
}

func TestKeywordPicksTheLongerKeyword(t *testing.T) {
	r := Match("เงินเดือนเดือนนี้ยังไม่เข้าเลย", sample)
	if r.Kind != Keyword || r.Best.ID != "salary" {
		t.Fatalf("got %+v", r)
	}
	r = Match("อยากลาป่วยพรุ่งนี้", sample)
	if r.Kind != Keyword || r.Best.ID != "leave" {
		t.Fatalf("got %+v", r)
	}
}

func TestSimilarityWithoutKeywords(t *testing.T) {
	r := Match("ชุดยูนิฟอร์มใหม่ขอได้ที่ไหน", sample)
	if r.Kind != Similar || r.Best.ID != "uniform" {
		t.Fatalf("got %+v", r)
	}
}

func TestAmbiguousOffersCandidates(t *testing.T) {
	items := []Item{
		{ID: "a", Question: "ลาป่วยต้องมีใบรับรองแพทย์ไหม", Answer: "x", Keywords: []string{"ลาป่วย"}},
		{ID: "b", Question: "ลาป่วยแจ้งใครก่อน", Answer: "y", Keywords: []string{"ลาป่วย"}},
	}
	r := Match("ลาป่วย", items)
	if r.Kind != Ambiguous || len(r.Candidates) != 2 {
		t.Fatalf("got %+v", r)
	}
}

func TestUnrelatedIsNone(t *testing.T) {
	for _, m := range []string{"วันนี้อากาศดีไหม", "สวัสดี", "", "   ?? "} {
		if r := Match(m, sample); r.Kind != None {
			t.Errorf("Match(%q) = %+v, want None", m, r)
		}
	}
	if r := Match("ลา", nil); r.Kind != None {
		t.Errorf("no items should give None, got %+v", r)
	}
}

func TestNeverReturnsMoreThanMaxCandidates(t *testing.T) {
	var items []Item
	for _, id := range []string{"1", "2", "3", "4", "5"} {
		items = append(items, Item{ID: id, Question: "ขอลางานล่วงหน้า" + id, Answer: id, Keywords: []string{"ลางาน"}})
	}
	r := Match("ลางาน", items)
	if r.Kind != Ambiguous || len(r.Candidates) > MaxCandidates {
		t.Fatalf("got %+v", r)
	}
}
