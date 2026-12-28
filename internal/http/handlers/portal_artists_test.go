package handlers

import "testing"

func TestArtistPatchHasBanking(t *testing.T) {
	bank := "BCA"
	if artistPatchHasBanking(artistPatchBody{}) {
		t.Fatal("empty body should not count as banking")
	}
	if !artistPatchHasBanking(artistPatchBody{BankName: &bank}) {
		t.Fatal("bank name should count as banking")
	}
}

func TestArtistPatchHasProfile(t *testing.T) {
	bio := "Printmaker"
	if artistPatchHasProfile(artistPatchBody{}) {
		t.Fatal("empty body should not count as profile")
	}
	if !artistPatchHasProfile(artistPatchBody{Bio: &bio}) {
		t.Fatal("bio should count as profile")
	}
}
