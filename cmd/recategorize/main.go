// Command recategorize checks stories filed before against the categories
// they would be filed under now (cron.ClassifyStory). It reads tab-separated
// lines (id, title, link, feed category, category) and writes those whose
// category would change (id, category, new category, title). It changes
// nothing: the lines are for a person to look over.
//
//	psql ... -At -F $'\t' -c "select a.id, a.title, a.source_url, coalesce(f.category,''), a.category
//	  from articles a left join feed_sources f on f.name = a.source_name where a.status = 'published'" |
//	  go run ./cmd/recategorize
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"bangla-news-aggregator/internal/cron"
)

func main() {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	seen, changed := 0, 0
	for in.Scan() {
		f := strings.Split(in.Text(), "\t")
		if len(f) != 5 {
			continue
		}
		seen++
		if now := cron.ClassifyStory(f[1], f[2], f[3]); now != f[4] {
			changed++
			fmt.Printf("%s\t%s\t%s\t%s\n", f[0], f[4], now, f[1])
		}
	}
	fmt.Fprintf(os.Stderr, "%d stories, %d would be filed elsewhere\n", seen, changed)
}
