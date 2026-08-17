package categorize

import "testing"

func TestNormalizeMerchant(t *testing.T) {
	cases := map[string]string{
		"":                                "",
		"  S Market  ":                    "s market",
		"Matti Meikäläinen-CRDT-6.94-f0ao3": "matti meikäläinen",
		"Matti Meikäläinen-DBIT-4.47-snjus": "matti meikäläinen",
		"ACME-CRDT-100.00-xyz":            "acme",
		"NETFLIX.COM":                     "netflix.com",
		"  a   b   c  ":                   "a b c",
		"Amazon - CRDT - 5.00 - ab12":     "amazon", // spaces around artifacts
	}
	for in, want := range cases {
		if got := NormalizeMerchant(in); got != want {
			t.Errorf("NormalizeMerchant(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClassifyExact(t *testing.T) {
	rules := []Rule{
		{ID: 1, CategoryID: 10, Pattern: "s market", MatchType: "exact"},
		{ID: 2, CategoryID: 11, Pattern: "NETFLIX.COM", MatchType: "exact"},
		{ID: 3, CategoryID: 12, Pattern: "acme", MatchType: "contains"},
	}
	cases := []struct {
		merchant  string
		wantID    int64
		wantFound bool
	}{
		{"s market", 10, true},
		{"netflix.com", 11, true},
		{"my acme corp ltd", 12, true},
		{"s-market", 0, false},
		{"", 0, false},
		{"some supermarket", 0, false},
	}
	for _, c := range cases {
		id, found := Classify(rules, c.merchant, "")
		if found != c.wantFound || id != c.wantID {
			t.Errorf("Classify(%q) = (%d, %v), want (%d, %v)", c.merchant, id, found, c.wantID, c.wantFound)
		}
	}
}

func TestClassifyFields(t *testing.T) {
	// Same pattern text, different fields, different categories: the field
	// decides which text each rule looks at.
	rules := []Rule{
		{ID: 1, CategoryID: 20, Pattern: "affitto", Field: FieldDescription, MatchType: MatchFuzzy},
		{ID: 2, CategoryID: 21, Pattern: "affitto", Field: FieldMerchant, MatchType: MatchFuzzy},
		{ID: 3, CategoryID: 22, Pattern: " you ", Field: FieldDescription, MatchType: MatchContains},
	}
	cases := []struct {
		merchant, desc string
		wantID         int64
		wantFound      bool
	}{
		// Description rule fires on the description; the merchant rule only
		// on the merchant text.
		{"spesa", "pagamento affitto luglio", 20, true},
		{"agente affitto", "canone", 21, true},
		{"", "affitto", 20, true},
		// The description rule fires on description text even when the
		// merchant is empty; the merchant rule cannot see description text.
		{"", "agente affitto", 20, true},
		{"affitto", "", 21, true},
		// contains ignores punctuation/whitespace via normalization.
		{"", "hey you! foo", 22, true},
		{"", "hey! foo", 0, false},
		// empty everything: nothing matches.
		{"", "", 0, false},
	}
	for _, c := range cases {
		id, found := Classify(rules, c.merchant, c.desc)
		if found != c.wantFound || id != c.wantID {
			t.Errorf("Classify(%q, %q) = (%d, %v), want (%d, %v)", c.merchant, c.desc, id, found, c.wantID, c.wantFound)
		}
	}
}

func TestFuzzyMatch(t *testing.T) {
	cases := []struct {
		pattern, target string
		want            bool
	}{
		// plain word containment, order irrelevant.
		{"centrale mercato", "mercato centrale", true},
		{"amazon", "amazon prime video", true},
		{"amazon prime video", "amazon", false},
		// punctuation/hyphens split words: "s market" matches "S-Market HK".
		{"s market", "S-Market HK", true},
		// stopword-short pattern words are skipped, but the pattern must
		// still contain at least one meaningful word.
		{"il", "il sole sorge", false},
		{"affitto", "affitto luglio", true},
		// one-typo tolerance on longer words.
		{"affito", "affitto luglio", true},     // single insertion
		{"AMAZON PRIME", "amazin prime", true}, // substitution, both ≥4
		{"amazon", "amazonia", false},          // edit distance 2: no typo tolerance
		// 3-letter words match exactly only: "pay" must not swallow "day".
		{"pay", "day", false},
		{"pay", "pay day", true},
		// empty sides never match.
		{"", "anything", false},
		{"affitto", "", false},
	}
	for _, c := range cases {
		if got := FuzzyMatch(c.pattern, c.target); got != c.want {
			t.Errorf("FuzzyMatch(%q, %q) = %v, want %v", c.pattern, c.target, got, c.want)
		}
	}
}

// TestIsP2P locks the detector against synthetic sample shapes: the
// connector populates neither MCC nor bank transaction codes, so everything
// rides on the narration.
func TestIsP2P(t *testing.T) {
	cases := []struct {
		name   string
		signal P2PSignal
		want   bool
	}{
		// From/To reference segments: the friend-transfer pattern (money in
		// "From X", money out "To X", names often end in a letter initial).
		{"friend in: From + initial", P2PSignal{Merchant: "luca bianchi", Narrative: "Example Video | From Luca B"}, true},
		{"friend in: reference + From", P2PSignal{Merchant: "anna verdi", Narrative: "Shared dinner | From Anna V"}, true},
		{"friend out: reference + To", P2PSignal{Merchant: "marco neri", Narrative: "dinner split | To Marco Neri"}, true},
		{"friend out: all caps", P2PSignal{Merchant: "paolo de luca", Narrative: "To PAOLO DE LUCA"}, true},
		{"friend in: transfer-from prefix", P2PSignal{Merchant: "mario rossi", Narrative: "Transfer from Mario Rossi"}, true},
		{"from/to segment after a for-reference", P2PSignal{Merchant: "paolo de luca", Narrative: "For ExampleSms | From Paolo De L"}, true},
		// Full SEPA credit to a person-shaped counterparty.
		{"sepa person credit", P2PSignal{Merchant: "test persona", Narrative: "TEST PERSONA | Note: versamento | Data Regolamento: 02/02/26 | Cod.Id.Ord: IT00 X000 | BONIFICO A VOSTRO FAVORE"}, true},
		// Never P2P: card payments, direct debits, self, payroll.
		{"card payment", P2PSignal{Merchant: "del 01/01/26", Narrative: "DEL 01/01/26 | Valuta EUR Paese Italia | C/O EXAMPLE SHOP SRL | CARTA N. 000000******0000 - CIRCUITO MASTERCARD | Cod. MCC 7311 | Causale Movimento: 01"}, false},
		{"card top-up via own card", P2PSignal{Merchant: "del 01/01/26", Narrative: "DEL 01/01/26 | Valuta EUR Paese Irlanda | C/O ExampleBank**0000* Dublin | CARTA N. 000000******0000 - CIRCUITO MASTERCARD | Cod. MCC 4829 | Causale Movimento: 01"}, false},
		{"direct debit", P2PSignal{Merchant: "core rcur prg.car.: 000000000000000", Narrative: "CORE RCUR Prg.Car.: 000000000000000 | SAMPLEMANDATE01 Example Payments S.a.r.l. et Cie S.C.A | Causale Movimento: TE | Addebito Diretto"}, false},
		{"top-up by own card", P2PSignal{Merchant: "top-up by *0000", Narrative: "Top-Up by *0000"}, false},
		{"payroll", P2PSignal{Merchant: "example employer spa", Narrative: "EXAMPLE EMPLOYER SPA | Note: STIPENDIO MESE | Data Regolamento: 04/04/26 | Cod.Id.Ord: IT00"}, false},
		{"company refund with sepa markers", P2PSignal{Merchant: "example services limited", Narrative: "Example Services Limited | Note: EXAMPLE01 | Data Regolamento: 03/03/26 | Cod.Id.Ord: IE00"}, false},
		{"debit movement code rows", P2PSignal{Merchant: "causale movimento: (6", Narrative: "Causale Movimento: (6 | Commissioni pagam. paesi NON UE"}, false},
		{"crypto exchange", P2PSignal{Merchant: "exchanged to usdc", Narrative: "Exchanged to USDC"}, false},
		{"cc pull", P2PSignal{Merchant: "cc pull 12408", Narrative: "Cc Pull 12408"}, false},
		// Bare-name rows are structurally identical in synthetic data (merchants
		// like "ExampleShop" and contacts like "Sample Person" narrate
		// exactly their name) — deliberately NOT flagged.
		{"bare merchant name", P2PSignal{Merchant: "exampleshop", Narrative: "ExampleShop"}, false},
		{"bare two-word merchant", P2PSignal{Merchant: "example market", Narrative: "Example Market"}, false},
		{"bare friend name (documented gap)", P2PSignal{Merchant: "sample person", Narrative: "Sample Person"}, false},
		// A raw MCC always wins (card/POS payment).
		{"mcc present kills from/to", P2PSignal{MerchantCategoryCode: "5411", Merchant: "mario rossi", Narrative: "From Mario Rossi"}, false},
		// Emptiness and sandbox/mock shapes.
		{"empty signal", P2PSignal{}, false},
		{"sandbox merchant", P2PSignal{Merchant: "s market", Narrative: "Grocery run"}, false},
		{"sandbox artifact income", P2PSignal{Merchant: "matti meikäläinen", Narrative: ""}, false},
	}
	for _, c := range cases {
		if got := IsP2P(c.signal); got != c.want {
			t.Errorf("%s: IsP2P(%+v) = %v, want %v", c.name, c.signal, got, c.want)
		}
	}
}

func TestReferenceForRule(t *testing.T) {
	cases := map[string]string{
		"spritz | From Mario Rossi":                        "spritz",
		"From Luca B":                                  "",
		"TEST PERSONA | Note: versamento | Cod.Id.Ord: X": "test persona",
		"": "",
	}
	for in, want := range cases {
		if got := ReferenceForRule(in); got != want {
			t.Errorf("ReferenceForRule(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeDescription(t *testing.T) {
	cases := map[string]string{
		"":                    "",
		"  Affitto   Luglio ": "affitto luglio",
		// Unlike merchants, descriptions never lose their trailer.
		"Dinner-CRDT-4.47-snjus": "dinner-crdt-4.47-snjus",
	}
	for in, want := range cases {
		if got := NormalizeDescription(in); got != want {
			t.Errorf("NormalizeDescription(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsInternalTransfer(t *testing.T) {
	own := []OwnAccount{
		{Name: "Matti Meikäläinen", Iban: "FI1234567890"},
		{Name: "Maija Meikäläinen", Iban: "FI0987654321"},
	}
	cases := []struct {
		name, acc string
		want      bool
	}{
		{"", "FI1234567890", true},          // by IBAN (exact)
		{"", "fi 12 34567890", true},        // IBAN with spaces, lowercase
		{"Matti Meikäläinen", "", true},         // by name
		{"matti meikäläinen", "", true},         // name case-insensitive
		{"S Market", "DE9999999999", false}, // external
		{"", "", false},
	}
	for _, c := range cases {
		if got := IsInternalTransfer(c.name, c.acc, own); got != c.want {
			t.Errorf("IsInternalTransfer(%q, %q) = %v, want %v", c.name, c.acc, got, c.want)
		}
	}
}
