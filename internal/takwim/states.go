package takwim

// State is a state or federal territory, by the key a public holiday names it with.
type State struct {
	Key, Name string
	Group     Group
}

var states = []State{
	{"johor", "Johor", GroupB},
	{"kedah", "Kedah", GroupA},
	{"kelantan", "Kelantan", GroupA},
	{"melaka", "Melaka", GroupB},
	{"negeri-sembilan", "Negeri Sembilan", GroupB},
	{"pahang", "Pahang", GroupB},
	{"perak", "Perak", GroupB},
	{"perlis", "Perlis", GroupB},
	{"pulau-pinang", "Pulau Pinang", GroupB},
	{"sabah", "Sabah", GroupB},
	{"sarawak", "Sarawak", GroupB},
	{"selangor", "Selangor", GroupB},
	{"terengganu", "Terengganu", GroupA},
	{"wp-kuala-lumpur", "W.P. Kuala Lumpur", GroupB},
	{"wp-labuan", "W.P. Labuan", GroupB},
	{"wp-putrajaya", "W.P. Putrajaya", GroupB},
}

// StatesOf lists the states of group g, in alphabetical order.
func StatesOf(g Group) []State {
	var in []State
	for _, s := range states {
		if s.Group == g {
			in = append(in, s)
		}
	}
	return in
}
