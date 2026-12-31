// Command split divides one cell's database over more cells. Stop that cell
// first. The old file is left as it is.
//
//	go run ./tools/split -db data/meetmate.db -cell 0 -cells 1 -into 4 -out data/cells
//
// Cell c of n becomes cells c, c+n, c+2n ... of the new number, so split every
// cell the same way.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"meetmate/internal/cell"
	"meetmate/internal/store"
)

func main() {
	log.SetFlags(0)
	from := flag.String("db", "", "database of the stopped cell")
	number := flag.Int("cell", 0, "its number")
	cells := flag.Int("cells", 1, "how many cells there are now")
	into := flag.Int("into", 0, "how many there will be: a multiple of -cells")
	out := flag.String("out", "data/cells", "folder for the new databases")
	flag.Parse()
	if *cells < 1 || *number < 0 || *number >= *cells || *into <= *cells || *into%*cells != 0 || *into > cell.Max {
		log.Fatalf("-cell must be below -cells, and -into a larger multiple of -cells, at most %d", cell.Max)
	}
	if _, err := os.Stat(*from); err != nil {
		log.Fatal(err)
	}
	db, err := store.Open(*from)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	total := 0
	for c := *number; c < *into; c += *cells {
		path := filepath.Join(*out, fmt.Sprintf("%d.db", c))
		if err := os.MkdirAll(*out, 0o700); err != nil {
			log.Fatal(err)
		}
		n, err := db.SplitInto(context.Background(), path, c == *number, func(key []byte) bool { return cell.Of(key, *into) == c })
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("cell %d: %d people, %s\n", c, n, path)
		total += n
	}
	fmt.Printf("%d people in all. The old file is unchanged; delete it once the new cells work.\n", total)
}
