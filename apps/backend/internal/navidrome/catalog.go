package navidrome

import (
	"context"
	"net/url"
	"slices"
	"strconv"

	"roomtone/internal/model"
)

type song struct {
	ID          string               `json:"id"`
	Title       string               `json:"title"`
	Artist      string               `json:"artist"`
	ArtistID    string               `json:"artistId"`
	Album       string               `json:"album"`
	AlbumID     string               `json:"albumId"`
	CoverArt    string               `json:"coverArt"`
	Duration    float64              `json:"duration"`
	Number      int                  `json:"track"`
	Disc        int                  `json:"discNumber"`
	Suffix      string               `json:"suffix"`
	ContentType string               `json:"contentType"`
	BitRate     int                  `json:"bitRate"`
	Starred     string               `json:"starred"`
	Genre       string               `json:"genre"`
	Year        int                  `json:"year"`
	ISRCs       []string             `json:"isrc"`
	Artists     []model.ArtistCredit `json:"artists"`
	Genres      []struct {
		Name string `json:"name"`
	} `json:"genres"`
}

type album struct {
	ID        string               `json:"id"`
	Name      string               `json:"name"`
	Title     string               `json:"title"`
	Artist    string               `json:"artist"`
	ArtistID  string               `json:"artistId"`
	Artists   []model.ArtistCredit `json:"artists"`
	CoverArt  string               `json:"coverArt"`
	Year      int                  `json:"year"`
	SongCount int                  `json:"songCount"`
	Duration  float64              `json:"duration"`
	Genre     string               `json:"genre"`
	Starred   string               `json:"starred"`
	Songs     []song               `json:"song"`
}

type artist struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	CoverArt   string  `json:"coverArt"`
	AlbumCount int     `json:"albumCount"`
	Starred    string  `json:"starred"`
	Albums     []album `json:"album"`
}

func (s song) track() model.Track {
	var genres []string
	if len(s.Genres) > 1 {
		genres = make([]string, 0, len(s.Genres))
		for _, genre := range s.Genres {
			if genre.Name != "" {
				genres = append(genres, genre.Name)
			}
		}
	}
	return model.Track{Artists: artistCredits(s.Artists, s.ArtistID, s.Artist), ISRCs: s.ISRCs,
		ID: s.ID, Title: s.Title, Artist: s.Artist, ArtistID: s.ArtistID,
		Album: s.Album, AlbumID: s.AlbumID, ArtworkID: s.CoverArt, DurationMs: int64(s.Duration * 1000),
		Number: s.Number, Disc: s.Disc, Format: s.Suffix, MIME: s.ContentType, BitRate: s.BitRate,
		Favorite: s.Starred != "", Genre: s.Genre, Genres: genres, Year: s.Year,
	}
}

func (a album) summary() model.Album {
	title := a.Name
	if title == "" {
		title = a.Title
	}
	return model.Album{
		ID: a.ID, Title: title, Artist: a.Artist, ArtistID: a.ArtistID, Artists: artistCredits(a.Artists, a.ArtistID, a.Artist), ArtworkID: a.CoverArt,
		Year: a.Year, TrackCount: a.SongCount, DurationMs: int64(a.Duration * 1000), Genre: a.Genre,
		Favorite: a.Starred != "",
	}
}

func artistCredits(credits []model.ArtistCredit, id, name string) []model.ArtistCredit {
	if len(credits) == 1 && credits[0].ID == id && credits[0].Name == name {
		return nil
	}
	return credits
}

func (a artist) summary() model.Artist {
	return model.Artist{ID: a.ID, Name: a.Name, ArtworkID: a.CoverArt, AlbumCount: a.AlbumCount, Favorite: a.Starred != ""}
}

func convert[A, B any](items []A, mapItem func(A) B) []B {
	results := make([]B, len(items))
	for i, item := range items {
		results[i] = mapItem(item)
	}
	return results
}

func page[A any](items []A, count int) model.Page[A] {
	hasMore := len(items) > count
	if hasMore {
		items = items[:count]
	}
	return model.Page[A]{Items: items, HasMore: hasMore}
}

func (c *Client) Albums(ctx context.Context, auth Credentials, sort string, offset, limit int) (model.Page[model.Album], error) {
	args := url.Values{"type": {sort}, "offset": {strconv.Itoa(offset)}, "size": {strconv.Itoa(limit + 1)}}
	data, err := fetch[struct {
		Albums []album `json:"album"`
	}](ctx, c, auth, "getAlbumList2", "albumList2", args)
	return page(convert(data.Albums, album.summary), limit), err
}

func (c *Client) Album(ctx context.Context, auth Credentials, id string) (model.AlbumDetail, error) {
	data, err := fetch[album](ctx, c, auth, "getAlbum", "album", idArgs(id))
	return model.AlbumDetail{Album: data.summary(), Tracks: convert(data.Songs, song.track)}, err
}

func (c *Client) Artists(ctx context.Context, auth Credentials, offset, limit int) (model.Page[model.Artist], error) {
	key, err := c.catalogKey(ctx, auth)
	if err != nil {
		return model.Page[model.Artist]{}, err
	}
	items, err := c.artistsIndex.get(ctx, auth, key, c.fetchArtists)
	offset = min(offset, len(items))
	return page(items[offset:min(offset+limit+1, len(items))], limit), err
}

func (c *Client) fetchArtists(ctx context.Context, auth Credentials) ([]model.Artist, error) {
	data, err := fetch[struct {
		Index []struct {
			Artists []artist `json:"artist"`
		} `json:"index"`
	}](ctx, c, auth, "getArtists", "artists", nil)
	results := make([]model.Artist, 0)
	for _, group := range data.Index {
		for _, a := range group.Artists {
			results = append(results, a.summary())
		}
	}
	return results, err
}

// CatalogTracks returns a private copy because callers may apply overrides and sort it.
func (c *Client) CatalogTracks(ctx context.Context, auth Credentials) ([]model.Track, error) {
	key, err := c.catalogKey(ctx, auth)
	if err != nil {
		return nil, err
	}
	items, err := c.tracksIndex.get(ctx, auth, key, c.fetchCatalogTracks)
	return slices.Clone(items), err
}

func (c *Client) fetchCatalogTracks(ctx context.Context, auth Credentials) ([]model.Track, error) {
	const limit = 1000
	results := make([]model.Track, 0)
	for offset := 0; ; offset += limit {
		args := url.Values{
			"query": {`""`}, "albumCount": {"0"}, "artistCount": {"0"},
			"songCount": {strconv.Itoa(limit)}, "songOffset": {strconv.Itoa(offset)},
		}
		data, err := fetch[collection](ctx, c, auth, "search3", "searchResult3", args)
		if err != nil {
			return nil, err
		}
		for _, item := range data.Tracks {
			results = append(results, item.track())
		}
		if len(data.Tracks) < limit {
			return results, nil
		}
	}
}

func (c *Client) Artist(ctx context.Context, auth Credentials, id string) (model.ArtistDetail, error) {
	data, err := fetch[artist](ctx, c, auth, "getArtist", "artist", idArgs(id))
	return model.ArtistDetail{Artist: data.summary(), Albums: convert(data.Albums, album.summary)}, err
}

func (c *Client) Track(ctx context.Context, auth Credentials, id string) (model.Track, error) {
	s, err := fetch[song](ctx, c, auth, "getSong", "song", idArgs(id))
	return s.track(), err
}

type collection struct {
	Tracks  []song   `json:"song"`
	Albums  []album  `json:"album"`
	Artists []artist `json:"artist"`
}

func (s collection) convert() model.Collection {
	return model.Collection{
		Tracks: convert(s.Tracks, song.track), Albums: convert(s.Albums, album.summary), Artists: convert(s.Artists, artist.summary),
	}
}

func (c *Client) SearchCollections(ctx context.Context, auth Credentials, query string, offset, limit int) (model.Search, error) {
	args := url.Values{"query": {query}, "songCount": {"0"}}
	for _, group := range []string{"album", "artist"} {
		args.Set(group+"Count", strconv.Itoa(limit+1))
		args.Set(group+"Offset", strconv.Itoa(offset))
	}
	data, err := fetch[collection](ctx, c, auth, "search3", "searchResult3", args)
	albums := page(data.Albums, limit)
	artists := page(data.Artists, limit)
	items := collection{Albums: albums.Items, Artists: artists.Items}
	return model.Search{Collection: items.convert(), HasMore: albums.HasMore || artists.HasMore}, err
}

func (c *Client) MatchingAlbums(ctx context.Context, auth Credentials, query string) ([]model.Album, error) {
	const limit = 250
	var result []model.Album
	for offset := 0; ; offset += limit {
		args := url.Values{"query": {query}, "albumCount": {strconv.Itoa(limit)}, "albumOffset": {strconv.Itoa(offset)}, "songCount": {"0"}, "artistCount": {"0"}}
		data, err := fetch[collection](ctx, c, auth, "search3", "searchResult3", args)
		if err != nil {
			return nil, err
		}
		result = append(result, convert(data.Albums, album.summary)...)
		if len(data.Albums) < limit {
			return result, nil
		}
	}
}

func (c *Client) Favorites(ctx context.Context, auth Credentials) (model.Collection, error) {
	data, err := fetch[collection](ctx, c, auth, "getStarred2", "starred2", nil)
	return data.convert(), err
}

func (c *Client) Favorite(ctx context.Context, auth Credentials, kind, id string, on bool) error {
	method := "unstar"
	if on {
		method = "star"
	}
	arg := map[string]string{"tracks": "id", "albums": "albumId", "artists": "artistId"}[kind]
	_, err := fetch[struct{}](ctx, c, auth, method, "", url.Values{arg: {id}})
	if err == nil {
		c.ClearCatalog()
	}
	return err
}

func (c *Client) Scrobble(ctx context.Context, auth Credentials, id string, playedAt int64) error {
	args := idArgs(id)
	args.Set("submission", "true")
	args.Set("time", strconv.FormatInt(playedAt, 10))
	_, err := fetch[struct{}](ctx, c, auth, "scrobble", "", args)
	return err
}
