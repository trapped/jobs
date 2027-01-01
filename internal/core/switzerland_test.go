package core

import "testing"

func TestSwissWorkplaceEvidence(t *testing.T) {
	query, err := CompileFilter("place:Switzerland title:staff")
	if err != nil || !query.Location || query.Company || query.Description {
		t.Fatal(query, err)
	}
	for _, test := range []struct {
		location, areas string
		swiss           bool
	}{
		{"London", "Switzerland · Spain", true}, {"Remote", "Suiza", true}, {"Zürich", "", true}, {"Geneva", "", true}, {"", "Genève", true},
		{"Bern", "", true}, {"St. Gallen", "", true}, {"Lausanne, VD", "", true}, {"Chiasso, Ticino", "", true}, {"Remote - CH", "", true},
		{"Suisse romande", "", true}, {"Baden AG", "", true}, {"Wittenbach", "", true}, {"Mägenwil", "", true}, {"Lugano", "", true},
		{"Dällikon", "", true}, {"St. Moritz", "", true}, {"Zürcher-Oberland", "", true}, {"Locarno", "", true},
		{"Sankt Gallen", "", true}, {"Zurigo", "", true}, {"Ginevra", "", true}, {"Brig · Wallis", "", true}, {"Meilen", "", true},
		{"Muri AG · Wohlen", "", true}, {"Crissier", "", true}, {"Weinfelden", "", true}, {"Fehraltorf", "", true},
		{"Palo Alto; Zurich", "United States", true}, {"Schwerzenbach", "", true}, {"Lachen", "", true},
		{"New York, USA · Genève", "", true}, {"Lake Geneva, WI | New Bern, NC", "United States", false},
		{"Boston; Geneva, Illinois", "United States", false}, {"Cham, Bayern", "", false},
		{"Hybrid", "Svizzera", true}, {"Schweiz", "", true}, {"CHE", "", true}, {"", "", false}, {"Prague", "", false},
		{"Remote", "Europe · EMEA", false}, {"Chandigarh, CH, India", "", false}, {"CH - Shanghai, China", "", false},
		{"Suisse, France", "", false}, {"Baden-Württemberg", "", false}, {"Baden-Baden", "", false}, {"Cham, Germany", "", false},
		{"Lake Zurich, IL", "", false}, {"Geneva, NY", "", false}, {"New Bern, NC", "", false}, {"Zugspitze", "", false},
		{"Zurich, Ontario", "", false}, {"Hochdorf, Deutschland", "", false}, {"St. Gallenkappelstraße, Berlin", "", false},
	} {
		j := Listing{Title: "Staff Software Engineer", Company: "Zürich AG", Description: "Office in Switzerland", Location: test.location, Areas: test.areas}
		f := Filter{Role: "Staff", Location: "Switzerland"}
		hit := Match(j, f, "local", "").LocationHit != ""
		if query.Matches(j) != test.swiss || hit != test.swiss {
			t.Errorf("%q, %q: query %t, location %t, want %t", test.location, test.areas, query.Matches(j), hit, test.swiss)
		}
	}
}

func TestPlaceRespectsLiteralScope(t *testing.T) {
	for _, test := range []struct {
		s, location string
		want        bool
	}{
		{"place:Switzerland", "Zug", true}, {"location:Switzerland", "Zug", false},
		{"place:Zürich", "Switzerland", false}, {"place:CH", "Basel", true},
		{"place:(Spain OR Schweiz)", "España", true}, {"place:Gene*", "Geneva", true},
		{"place:Spain NOT location:Spain", "Barcelona, ES", true},
		{"place:ES", "España", true}, {"place:Spain", "Es posible", false},
		{"place:CH AND NOT location:Switzerland", "Palo Alto; Zurich", true},
		{"title:staff NOT place:Switzerland", "Lausanne", false},
		{"title:staff NOT place:Switzerland", "Paris", true},
	} {
		q, err := Compile(Filter{Role: test.s, TitleOnly: true})
		if err != nil || q == nil || !q.Location || q.Matches(Listing{Title: "Staff", Location: test.location}) != test.want {
			t.Fatal(test, q, err)
		}
	}
}
