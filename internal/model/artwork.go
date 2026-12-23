package model

type Query struct {
	Command, Tag, PID, Rank, Quality string
	Page, Count                      int
	Adult, ExcludeAI, Portrait       bool
}

type Work struct {
	PID, Title, Author, URL string
	Page, Pages             int
	Width, Height           int
	Tags                    []string
	Rating                  int // -1 means missing metadata
	AI, Manga               bool
}

type Batch struct {
	Works []Work
	Next  string
}

// Portrait works have a width to height ratio within these bounds, around 3:4.
const PortraitMin, PortraitMax = 0.6, 0.9

func (w Work) Portrait() bool {
	ratio := float64(w.Width) / float64(max(w.Height, 1))
	return ratio >= PortraitMin && ratio <= PortraitMax
}
