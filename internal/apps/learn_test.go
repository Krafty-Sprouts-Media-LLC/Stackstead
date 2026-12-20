package apps

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/booking"
)

// #2034: a new part of a kind the owner already runs books what the owner's
// own parts of that kind book, not half its limit, and says so.
func TestLearnBooksWhatYourOwnPartsOfItsKindBook(t *testing.T) {
	const press = "ghcr.io/krafty-sprouts-media-llc/stacksteadpress:1.2.2"
	p := Proposal{Name: "salusian", Parts: []Part{
		{Name: "web", Kind: KindImage, Image: press, MemoryMB: 512},
		{Name: "worker", Kind: KindImage, Image: press, MemoryMB: 256},
		{Name: "mariadb", Kind: KindDatabase, Image: "mariadb:11.8", Engine: "mariadb", MemoryMB: 384},
	}}
	p.FillBooking()
	if before := p.BookMB(); before != 256+128+192 {
		t.Fatalf("before learning: books %d MB, want half of each limit (576)", before)
	}
	p.Learn(map[string]int64{
		booking.Key(press, "web"):              300 << 20,
		booking.Key("mariadb:11.8", "MariaDB"): 210 << 20,
	})
	web, worker, db := p.Parts[0], p.Parts[1], p.Parts[2]
	if web.EstimateMB != 300 || !web.EstimateYours || web.BookMB() != 300 {
		t.Fatalf("web = %d MB yours %v books %d", web.EstimateMB, web.EstimateYours, web.BookMB())
	}
	if worker.EstimateYours || worker.BookMB() != 128 {
		t.Fatalf("worker, never seen: yours %v books %d, want half its limit", worker.EstimateYours, worker.BookMB())
	}
	if db.EstimateMB != 210 || !db.EstimateYours || db.EstimateDatabaseMB != 210 {
		t.Fatalf("mariadb = %+v", db)
	}
	if got := p.BookMB(); got != 300+128+210 {
		t.Fatalf("after learning: books %d MB, want 638", got)
	}
}
