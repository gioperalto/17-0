package catalog

import (
	"compress/gzip"
	"fmt"
	"io"
	"os"

	"github.com/gioperalto/17-0/internal/nfldata"
)

// Build reads local nflverse assets for every season from 2000 through last.
// last must be a completed season; an incomplete schedule fails validation.
func Build(dir string, last int) (Catalog, []SeasonAudit, error) {
	if dir == "" || last < 2000 || last > 9999 {
		return Catalog{}, nil, fmt.Errorf("input directory and valid last season are required")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Catalog{}, nil, err
	}
	defer root.Close()
	f, err := root.Open("games.csv")
	if err != nil {
		return Catalog{}, nil, err
	}
	schedule, err := nfldata.ReadSchedule(f)
	f.Close()
	if err != nil {
		return Catalog{}, nil, fmt.Errorf("games.csv: %w", err)
	}
	b := builder{schedule: schedule}
	for year := 2000; year <= last; year++ {
		if err := validateSchedule(schedule, year); err != nil {
			return Catalog{}, nil, err
		}
		if err := b.addFiles(root, year); err != nil {
			return Catalog{}, nil, fmt.Errorf("season %d: %w", year, err)
		}
	}
	return b.finish()
}

func validateSchedule(s *nfldata.Schedule, year int) error {
	_, games := s.Season(year)
	wantTeams, wantGames := 32, 16
	if year < 2002 {
		wantTeams = 31
	}
	if year >= 2021 {
		wantGames = 17
	}
	counts := map[string]int{}
	for _, g := range games {
		counts[g.Team.Franchise]++
	}
	if len(counts) != wantTeams {
		return fmt.Errorf("%d schedule: got %d franchises, want %d", year, len(counts), wantTeams)
	}
	for _, g := range games {
		f := g.Team.Franchise
		want := wantGames
		if year == 2022 && (f == "BUF" || f == "CIN") {
			want--
		}
		if n := counts[f]; n != want {
			return fmt.Errorf("%d schedule: %s has %d completed games, want %d", year, f, n, want)
		}
	}
	return nil
}

func (b *builder) addFiles(root *os.Root, year int) error {
	var files []*os.File
	defer func() {
		for _, f := range files {
			f.Close()
		}
	}()
	open := func(name string) (*os.File, error) {
		f, err := root.Open(name)
		if err == nil {
			files = append(files, f)
		}
		return f, err
	}
	player, err := open(fmt.Sprintf("player%d.csv", year))
	if err != nil {
		return err
	}
	team, err := open(fmt.Sprintf("team%d.csv", year))
	if err != nil {
		return err
	}
	pbp, err := open(fmt.Sprintf("pbp%d.csv.gz", year))
	if err != nil {
		return err
	}
	z, err := gzip.NewReader(pbp)
	if err != nil {
		return fmt.Errorf("PBP gzip: %w", err)
	}
	defer z.Close()
	var injury io.Reader
	if year >= 2009 {
		f, err := open(fmt.Sprintf("injuries%d.csv", year))
		if err != nil {
			return err
		}
		injury = f
	}
	return b.addSeason(year, inputs{player, team, z, injury})
}
