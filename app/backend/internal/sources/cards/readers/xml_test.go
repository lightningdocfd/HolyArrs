package readers

import "testing"

func TestOddNameKeepsTheWholeList(t *testing.T) {
	rows, err := xmlRows([]byte("<rss><channel><item><title>Tom &agrave; la\x0b ferme</title></item><item><title>Fast & Furious</title></item></channel></rss>"))
	if err != nil || len(rows) != 2 {
		t.Fatalf("%d rows, %v", len(rows), err)
	}
	if got, _ := rows[0].get("title", ""); got != "Tom à la ferme" {
		t.Errorf("title %q", got)
	}
}
