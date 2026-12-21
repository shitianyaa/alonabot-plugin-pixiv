package model

type Query struct {
	Command, Tag, PID, Rank, Quality string
	Page, Count                      int
	Adult, ExcludeAI                 bool
}

type Work struct {
	PID, Title, URL string
	Page, Pages     int
	Tags            []string
	Rating          int // -1 means missing metadata
}

type Batch struct {
	Works []Work
	Next  string
}
