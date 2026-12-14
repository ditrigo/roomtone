package api

import (
	"slices"
	"strings"

	"roomtone/internal/model"
)

func metadataKey(text string) string {
	return strings.Join(searchWords(text), " ")
}

func sameMetadataName(a, b string) bool {
	return a != "" && b != "" && metadataKey(a) == metadataKey(b)
}

func pickMetadata(candidates []model.SourceMetadata, match func(model.SourceMetadata) bool) (model.SourceMetadata, string) {
	var picked model.SourceMetadata
	for _, candidate := range candidates {
		if !match(candidate) {
			continue
		}
		if picked.ID != "" && picked.ID != candidate.ID {
			return model.SourceMetadata{}, "ambiguous"
		}
		picked = candidate
	}
	if picked.ID == "" {
		return picked, "unmatched"
	}
	return picked, ""
}

func trackMetadataMatch(track model.Track, source model.SourceMetadata, linkedRelease bool) bool {
	if !sameMetadataName(track.Title, source.Title) {
		return false
	}
	if len(track.ISRCs) > 0 && source.ISRC != "" {
		return slices.ContainsFunc(track.ISRCs, func(tag string) bool {
			return strings.EqualFold(strings.ReplaceAll(strings.TrimSpace(tag), "-", ""), source.ISRC)
		}) && (linkedRelease || track.Album == "" || sameMetadataName(track.Album, source.Album))
	}
	gap := track.DurationMs - source.DurationMs
	if track.DurationMs <= 0 || source.DurationMs <= 0 || gap < -3000 || gap > 3000 {
		return false
	}
	if linkedRelease {
		return (track.Number <= 0 || source.TrackNumber <= 0 || track.Number == source.TrackNumber) &&
			(track.Disc <= 0 || source.DiscNumber <= 0 || track.Disc == source.DiscNumber)
	}
	if !sameMetadataName(track.Album, source.Album) {
		return false
	}
	return sameMetadataName(track.Artist, source.Artist) ||
		slices.ContainsFunc(track.Artists, func(credit model.ArtistCredit) bool {
			return sameMetadataName(credit.Name, source.Artist)
		})
}
