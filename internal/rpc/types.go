package rpc

// Package describes one AUR package as returned by the AUR RPC v5 interface.
// JSON tags match the RPC field names exactly; slice fields use
// omitempty, pointer fields distinguish "absent" from zero values.
type Package struct {
	ID             int      `json:"ID"`
	Name           string   `json:"Name"`
	PackageBaseID  int      `json:"PackageBaseID"`
	PackageBase    string   `json:"PackageBase"`
	Version        string   `json:"Version"`
	Description    *string  `json:"Description"`
	URL            *string  `json:"URL"`
	NumVotes       int      `json:"NumVotes"`
	Popularity     float64  `json:"Popularity"`
	OutOfDate      *int64   `json:"OutOfDate"`
	Maintainer     *string  `json:"Maintainer"`
	FirstSubmitted int64    `json:"FirstSubmitted"`
	LastModified   int64    `json:"LastModified"`
	URLPath        string   `json:"URLPath"`
	Depends        []string `json:"Depends,omitempty"`
	MakeDepends    []string `json:"MakeDepends,omitempty"`
	OptDepends     []string `json:"OptDepends,omitempty"`
	CheckDepends   []string `json:"CheckDepends,omitempty"`
	Conflicts      []string `json:"Conflicts,omitempty"`
	Provides       []string `json:"Provides,omitempty"`
	Replaces       []string `json:"Replaces,omitempty"`
	Groups         []string `json:"Groups,omitempty"`
	License        []string `json:"License,omitempty"`
	Keywords       []string `json:"Keywords,omitempty"`
}
