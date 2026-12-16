package models

// Tag is a label. It has no ant.Base, because nothing needs its timestamps:
// a plain struct with an ID is a model too.
type Tag struct {
	ID   int64
	Name string `ant:"unique"`
}
