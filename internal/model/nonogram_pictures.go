package model

// The built-in nonogram pictures, drawn for Plenum (original works, see
// web/src/lib/nonogram.ts, which holds the same pictures with their
// names; TestNonogramPictures checks that both match and that every
// picture is solvable by line logic alone).

// NonogramPicture is a built-in picture: "1" filled and "0" empty, row by
// row.
type NonogramPicture struct {
	Rows, Cols int
	Cells      string
}

func picture(rows ...string) NonogramPicture {
	cells := ""
	for _, r := range rows {
		for _, ch := range r {
			if ch == '#' {
				cells += "1"
			} else {
				cells += "0"
			}
		}
	}
	return NonogramPicture{Rows: len(rows), Cols: len(rows[0]), Cells: cells}
}

// NonogramPictures are the built-in pictures by name.
var NonogramPictures = map[string]NonogramPicture{
	"heart": picture(
		".##....##.",
		"####..####",
		"##########",
		"##########",
		"##########",
		".########.",
		"..######..",
		"...####...",
		"....##....",
		"..........",
	),
	"star": picture(
		"....##....",
		"....##....",
		"...####...",
		"##########",
		".########.",
		"..######..",
		"..######..",
		".###..###.",
		".##....##.",
		"##......##",
	),
	"house": picture(
		"....##....",
		"...####...",
		"..######..",
		".########.",
		"##########",
		".########.",
		".##.##.##.",
		".##.##.##.",
		".###..###.",
		".###..###.",
	),
	"tree": picture(
		"....##....",
		"...####...",
		"..######..",
		"...####...",
		"..######..",
		".########.",
		"##########",
		"....##....",
		"....##....",
		"...####...",
	),
	"cat": picture(
		"#........#",
		"##......##",
		"###....###",
		"##########",
		"#.##..##.#",
		"##########",
		"####..####",
		"###.##.###",
		".########.",
		"..######..",
	),
	"smiley": picture(
		"..######..",
		".########.",
		"##########",
		"###.##.###",
		"###.##.###",
		"##########",
		"##.####.##",
		"###....###",
		".########.",
		"..######..",
	),
	"boat": picture(
		"....#.....",
		"....##....",
		"....###...",
		"....####..",
		"....#####.",
		"....#.....",
		"##########",
		".########.",
		"..######..",
		"..........",
	),
	"snowflake": picture(
		"....#....",
		".#.###.#.",
		"..##.##..",
		".##.#.##.",
		"####.####",
		".##.#.##.",
		"..##.##..",
		".#.###.#.",
		"....#....",
	),
}
