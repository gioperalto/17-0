// Package nfldata normalizes offline nflverse inputs. It does not fetch data.
package nfldata

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

const scheduleColumns = "game_id season game_type week away_team away_score home_team home_score"
const weeklyColumns = "game_id season season_type week team opponent_team"
const playerColumns = weeklyColumns + " player_id position player_display_name"
const teamColumns = weeklyColumns

type row map[string]string

// readTable projects required columns by name. Other columns may be added or
// reordered upstream without affecting the contract.
func readTable(r io.Reader, required string) ([]row, error) {
	c := csv.NewReader(r)
	header, err := c.Read()
	if err != nil {
		return nil, fmt.Errorf("CSV header: %w", err)
	}
	indices := make(map[string]int, len(header))
	for i, name := range header {
		if name == "" {
			return nil, fmt.Errorf("empty column name at index %d", i)
		}
		if _, ok := indices[name]; ok {
			return nil, fmt.Errorf("duplicate column %q", name)
		}
		indices[name] = i
	}
	columns := strings.Fields(required)
	for _, name := range columns {
		if _, ok := indices[name]; !ok {
			return nil, fmt.Errorf("missing column %q", name)
		}
	}
	var rows []row
	for {
		cells, err := c.Read()
		if err == io.EOF {
			return rows, nil
		}
		if err != nil {
			return nil, err
		}
		record := make(row, len(columns))
		for _, name := range columns {
			record[name] = cells[indices[name]]
		}
		rows = append(rows, record)
	}
}
