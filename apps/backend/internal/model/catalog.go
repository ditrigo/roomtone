package model

import (
	"slices"
	"strconv"
	"strings"
)

func (t Track) HasArtist(id string) bool {
	return t.ArtistID == id || slices.ContainsFunc(t.Artists, func(credit ArtistCredit) bool { return credit.ID == id })
}

// TrackMetadata is a Roomtone override. Navidrome's original tags remain intact.
type TrackMetadata struct {
	Title  *string `json:"title,omitempty"`
	Artist *string `json:"artist,omitempty"`
	Album  *string `json:"album,omitempty"`
	Genre  *string `json:"genre,omitempty"`
	Year   *int    `json:"year,omitempty"`
}

type TrackOverride struct {
	Source          *SourceMetadata
	ExternalArtists map[string]string // Provider artist ID to a uniquely linked Roomtone artist.
	GainDB          *float64
	AlbumID         string
	AlbumTitle      string
	Metadata        TrackMetadata
	ArtworkID       string
}

func (o TrackOverride) Apply(track *Track) {
	track.GainDB = o.GainDB
	track.SourceMetadata = o.Source
	track.DisplayArtists, track.ArtworkURL = nil, ""
	if source := o.Source; source != nil {
		if source.Title != "" && o.Metadata.Title == nil {
			track.Title = source.Title
		}
		if (source.Artist != "" || len(source.Contributors) != 0) && o.Metadata.Artist == nil {
			track.DisplayArtists = source.displayCredits(track.Artists, ArtistCredit{ID: track.ArtistID, Name: track.Artist}, o.ExternalArtists)
			track.Artist = creditNames(track.DisplayArtists)
			track.Artists = slices.Clip(track.Artists)
			for _, artist := range track.DisplayArtists {
				if artist.ID != "" && !slices.ContainsFunc(track.Artists, func(credit ArtistCredit) bool { return credit.ID == artist.ID }) {
					track.Artists = append(track.Artists, artist)
				}
			}
		}
		if source.Album != "" && o.Metadata.Album == nil {
			track.Album = source.Album
		}
		if year := source.Year(); year > 0 && o.Metadata.Year == nil {
			track.Year = year
		}
		if source.Genre != "" && o.Metadata.Genre == nil {
			track.Genre, track.Genres = source.Genre, nil
		}
		track.ArtworkURL = source.ImageURL
	}
	if value := o.Metadata.Title; value != nil {
		track.Title = *value
	}
	if value := o.Metadata.Artist; value != nil && *value != track.Artist {
		track.Artist = *value
		track.ArtistID, track.Artists = "", nil
	}
	if value := o.Metadata.Album; value != nil {
		track.Album = *value
	}
	if value := o.Metadata.Genre; value != nil {
		track.Genre = *value
		track.Genres = nil
	}
	if value := o.Metadata.Year; value != nil {
		track.Year = *value
	}
	if o.AlbumID != "" {
		track.AlbumID, track.Album = o.AlbumID, o.AlbumTitle
	}
	if o.ArtworkID != "" {
		track.ArtworkID = o.ArtworkID
		track.ArtworkURL = ""
	}
}

func (s SourceMetadata) Year() int {
	if len(s.Date) < 4 {
		return 0
	}
	year, _ := strconv.Atoi(s.Date[:4])
	return year
}

func (s SourceMetadata) ApplyToAlbum(album *Album) {
	album.SourceMetadata = &s
	if s.Title != "" {
		album.Title = s.Title
	}
	if s.Artist != "" || len(s.Contributors) != 0 {
		album.DisplayArtists = s.displayCredits(album.Artists, ArtistCredit{ID: album.ArtistID, Name: album.Artist}, nil)
		album.Artist = creditNames(album.DisplayArtists)
	}
	if year := s.Year(); year > 0 {
		album.Year = year
	}
	if s.Genre != "" {
		album.Genre = s.Genre
	}
	album.ArtworkURL = s.ImageURL
}

func (s SourceMetadata) ApplyToArtist(artist *Artist) {
	artist.SourceMetadata = &s
	if s.Title != "" {
		artist.Name = s.Title
	}
	artist.ArtworkURL = s.ImageURL
}

func (s SourceMetadata) displayCredits(native []ArtistCredit, primary ArtistCredit, links map[string]string) []ArtistCredit {
	original := append(slices.Clone(native), primary)
	contributors := s.Contributors
	if len(contributors) == 0 {
		contributors = []ArtistCredit{{Name: s.Artist}}
	}
	credits := make([]ArtistCredit, 0, len(contributors))
	for _, contributor := range contributors {
		id := links[contributor.ID]
		if id == "" {
			for _, credit := range original {
				if credit.ID == "" || !strings.EqualFold(strings.TrimSpace(credit.Name), strings.TrimSpace(contributor.Name)) {
					continue
				}
				if id != "" && id != credit.ID {
					id = ""
					break
				}
				id = credit.ID
			}
		}
		credits = append(credits, ArtistCredit{ID: id, Name: contributor.Name})
	}
	return credits
}

func creditNames(credits []ArtistCredit) string {
	names := make([]string, 0, len(credits))
	for _, credit := range credits {
		if !slices.Contains(names, credit.Name) {
			names = append(names, credit.Name)
		}
	}
	return strings.Join(names, ", ")
}

type CatalogFilters struct {
	Genres []string `json:"genres"`
	Years  []int    `json:"years"`
}

type CatalogPage struct {
	Page[Track]
	Filters CatalogFilters `json:"filters"`
}

type DuplicateGroup struct {
	Tracks []Track `json:"tracks"`
}

type SourceMetadata struct {
	ID           string         `json:"id"`
	Resource     string         `json:"resource"`
	Provider     string         `json:"provider,omitempty"`
	Title        string         `json:"title"`
	Artist       string         `json:"artist,omitempty"`
	Contributors []ArtistCredit `json:"contributors,omitempty"`
	Album        string         `json:"album,omitempty"`
	Date         string         `json:"date,omitempty"`
	Country      string         `json:"country,omitempty"`
	Type         string         `json:"type,omitempty"`
	Comment      string         `json:"comment,omitempty"`
	ImageURL     string         `json:"imageUrl,omitempty"`
	SourceURL    string         `json:"sourceUrl,omitempty"`
	Genre        string         `json:"genre,omitempty"`
	Label        string         `json:"label,omitempty"`
	FanCount     int            `json:"fanCount,omitempty"`
	AlbumCount   int            `json:"albumCount,omitempty"`
	ISRC         string         `json:"isrc,omitempty"`
	DurationMs   int64          `json:"durationMs,omitempty"`
	TrackNumber  int            `json:"trackNumber,omitempty"`
	DiscNumber   int            `json:"discNumber,omitempty"`
}

// RemoveTracks keeps the cursor on its original track whenever that track survives.
func (p *Playback) RemoveTracks(deleted map[string]bool) bool {
	if len(deleted) == 0 {
		return false
	}
	original := p.Index
	index := original
	tracks := p.Tracks[:0]
	for i, track := range p.Tracks {
		if !deleted[track.ID] {
			tracks = append(tracks, track)
		} else if i < original {
			index--
		} else if i == original {
			p.PositionMs = 0
		}
	}
	if len(tracks) == len(p.Tracks) {
		return false
	}
	p.Tracks = tracks
	p.Index = min(index, len(tracks)-1)
	return true
}
