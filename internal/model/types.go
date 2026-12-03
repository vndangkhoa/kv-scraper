package model

import "time"

// SubtitleTrack matches Clean KV-Netflix's subtitle DTO.
type SubtitleTrack struct {
	Label   string `json:"label"`
	Lang    string `json:"lang"`
	URL     string `json:"url"`
	Default bool   `json:"default,omitempty"`
}

// Episode matches Clean KV-Netflix's Episode DTO.
type Episode struct {
	Number     int             `json:"number"`
	Title      string          `json:"title"`
	URL        string          `json:"url"`
	ServerName string          `json:"serverName"`
	EmbedURL   string          `json:"embedUrl,omitempty"`
	Subtitles  []SubtitleTrack `json:"subtitles,omitempty"`
}

// CastMember matches Clean KV-Netflix's CastMember DTO.
type CastMember struct {
	Name      string `json:"name"`
	Avatar    string `json:"avatar,omitempty"`
	Character string `json:"character,omitempty"`
	Slug      string `json:"slug,omitempty"`
}

// RophimMovie matches Clean KV-Netflix's RophimMovie DTO field-for-field.
type RophimMovie struct {
	ID            string       `json:"id"`
	Title         string       `json:"title"`
	OriginalTitle string       `json:"originalTitle"`
	Slug          string       `json:"slug"`
	Thumbnail     string       `json:"thumbnail"`
	Backdrop      string       `json:"backdrop"`
	Year          int          `json:"year"`
	Rating        string       `json:"rating"`
	Time          string       `json:"time"`
	Duration      int          `json:"duration"`
	Quality       string       `json:"quality"`
	Lang          string       `json:"lang"`
	Genre         string       `json:"genre"`
	Description   string       `json:"description"`
	Category      string       `json:"category"`
	Provider      string       `json:"provider"`
	Cast          []string     `json:"cast"`
	CastDetails   []CastMember `json:"castDetails,omitempty"`
	Director      string       `json:"director"`
	Country       string       `json:"country"`
	TMDBID        string       `json:"tmdbId,omitempty"`
	IMDbID        string       `json:"imdbId,omitempty"`
	Episodes      []Episode    `json:"episodes"`
	TrailerURL    string       `json:"trailerURL"`
}

// Category represents a genre or country option.
type Category struct {
	Name string `json:"Name"`
	Slug string `json:"Slug"`
}

// Manifest describes this scraper addon to Clean KV-Netflix.
type Manifest struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Description  string   `json:"description"`
	Capabilities []string `json:"capabilities"`
	SourceCount  int      `json:"sourceCount"`
}

// EndpointTemplates defines generic URL patterns a user injects for an external JSON source.
type EndpointTemplates struct {
	HomeURL        string            `json:"homeUrl,omitempty"`
	ListURL        string            `json:"listUrl,omitempty"`
	ListSlugs      []string          `json:"listSlugs,omitempty"`
	CountryURL     string            `json:"countryUrl,omitempty"`
	CountrySlugs   []string          `json:"countrySlugs,omitempty"`
	CategoryURL    string            `json:"categoryUrl,omitempty"`
	CategoryRoutes map[string]string `json:"categoryRoutes,omitempty"`
	SearchURL        string            `json:"searchUrl,omitempty"`
	DetailURL        string            `json:"detailUrl,omitempty"`
	EpisodeDetailURL string            `json:"episodeDetailUrl,omitempty"`
	GenresURL        string            `json:"genresUrl,omitempty"`
	CountriesURL   string            `json:"countriesUrl,omitempty"`
}

// FieldMapping lets users map arbitrary REST JSON shapes using comma-separated dot paths.
type FieldMapping struct {
	ListItemsPath      string `json:"listItemsPath,omitempty"`
	ImageDomainPath    string `json:"imageDomainPath,omitempty"`
	DetailMoviePath    string `json:"detailMoviePath,omitempty"`
	DetailEpisodesPath string `json:"detailEpisodesPath,omitempty"`

	ID            string `json:"id,omitempty"`
	Slug          string `json:"slug,omitempty"`
	Title         string `json:"title,omitempty"`
	OriginalTitle string `json:"originalTitle,omitempty"`
	Description   string `json:"description,omitempty"`
	Thumbnail     string `json:"thumbnail,omitempty"`
	Backdrop      string `json:"backdrop,omitempty"`
	Year          string `json:"year,omitempty"`
	Quality       string `json:"quality,omitempty"`
	Lang          string `json:"lang,omitempty"`
	Time          string `json:"time,omitempty"`
	Director      string `json:"director,omitempty"`
	Cast          string `json:"cast,omitempty"`
	Category      string `json:"category,omitempty"`
	Country       string `json:"country,omitempty"`
	TrailerURL    string `json:"trailerUrl,omitempty"`
	TMDBID        string `json:"tmdbId,omitempty"`
	IMDbID        string `json:"imdbId,omitempty"`

	ServerName       string `json:"serverName,omitempty"`
	ServerItems      string `json:"serverItems,omitempty"`
	EpisodeName      string `json:"episodeName,omitempty"`
	EpisodeStream    string `json:"episodeStream,omitempty"`
	EpisodeEmbed     string `json:"episodeEmbed,omitempty"`
	EpisodeSubtitles string `json:"episodeSubtitles,omitempty"`
}

// SourceConfig represents a single user-injected external JSON media source.
type SourceConfig struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Enabled        bool              `json:"enabled"`
	BaseURL        string            `json:"baseUrl"`
	Mirrors        []string          `json:"mirrors,omitempty"`
	ImageBaseURL   string            `json:"imageBaseUrl,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	TimeoutSeconds int               `json:"timeoutSeconds,omitempty"`
	Endpoints      EndpointTemplates `json:"endpoints"`
	Fields         FieldMapping      `json:"fields,omitempty"`
	UpdatedAt      time.Time         `json:"updatedAt,omitempty"`
}

// TestReport summarizes a live source test executed from /api/sources/test.
type TestReport struct {
	OK                bool     `json:"ok"`
	ListURL           string   `json:"listUrl,omitempty"`
	ItemCount         int      `json:"itemCount"`
	SampleTitles      []string `json:"sampleTitles,omitempty"`
	DetailURL         string   `json:"detailUrl,omitempty"`
	EpisodeCount      int      `json:"episodeCount"`
	Servers           []string `json:"servers,omitempty"`
	DetailRootKeys    []string `json:"detailRootKeys,omitempty"`
	DetailMovieKeys   []string `json:"detailMovieKeys,omitempty"`
	SampleEpisodeKeys []string `json:"sampleEpisodeKeys,omitempty"`
	Error             string   `json:"error,omitempty"`
}

// SyncConfig persists remote repository sync settings (sync.json) including any private token.
type SyncConfig struct {
	URL             string    `json:"url"`
	Token           string    `json:"token,omitempty"`
	AutoSyncMinutes int       `json:"autoSyncMinutes,omitempty"`
	Mode            string    `json:"mode,omitempty"`
	LastSyncAt      time.Time `json:"lastSyncAt,omitempty"`
	LastSyncError   string    `json:"lastSyncError,omitempty"`
	LastSyncCount   int       `json:"lastSyncCount,omitempty"`
}

// SyncStatus is returned to API/UI clients with the raw token redacted.
type SyncStatus struct {
	URL             string    `json:"url"`
	HasToken        bool      `json:"hasToken"`
	AutoSyncMinutes int       `json:"autoSyncMinutes"`
	Mode            string    `json:"mode"`
	LastSyncAt      time.Time `json:"lastSyncAt,omitempty"`
	LastSyncError   string    `json:"lastSyncError,omitempty"`
	LastSyncCount   int       `json:"lastSyncCount"`
}

// SourceHealth reports live connectivity, latency, and item count for a single configured source.
type SourceHealth struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Enabled   bool      `json:"enabled"`
	Status    string    `json:"status"`
	LatencyMs int64     `json:"latencyMs"`
	ItemCount int       `json:"itemCount"`
	Error     string    `json:"error,omitempty"`
	CheckedAt time.Time `json:"checkedAt"`
}

// DefaultFieldMapping returns standard fallback dot-paths covering common REST JSON movie APIs.
func DefaultFieldMapping() FieldMapping {
	return FieldMapping{
		ListItemsPath:      "data.items,items,results,movies,data",
		ImageDomainPath:    "data.APP_DOMAIN_CDN_IMAGE,APP_DOMAIN_CDN_IMAGE,imageBaseUrl,image_base_url",
		DetailMoviePath:    "data.item,data.movie,data.film,movie,film,item,result,data.result,data",
		DetailEpisodesPath: "data.item.episodes,data.movie.episodes,data.film.episodes,data.episodes,episodes,movie.episodes,film.episodes,item.episodes,data.servers,servers,movie.servers,data.item.servers,data.seasons,seasons",

		ID:            "_id,id,slug",
		Slug:          "slug,id",
		Title:         "name,title",
		OriginalTitle: "origin_name,original_title,originalTitle",
		Description:   "content,description,overview",
		Thumbnail:     "poster_url,thumb_url,thumbnail,poster",
		Backdrop:      "thumb_url,backdrop_url,backdrop,poster_url",
		Year:          "year,release_year",
		Quality:       "quality,episode_current",
		Lang:          "lang,language",
		Time:          "time,duration",
		Director:      "director",
		Cast:          "actor,cast,casts",
		Category:      "category,categories,genres",
		Country:       "country,countries",
		TrailerURL:    "trailer_url,trailerURL,trailer",
		TMDBID:        "tmdb.id,tmdb_id,tmdbId",
		IMDbID:        "imdb.id,imdb_id,imdbId",

		ServerName:       "server_name,serverName,server,label,name,title",
		ServerItems:      "server_data,items,episodes,data,list,links,sources,streams,servers",
		EpisodeName:      "name,title,episode_name,slug",
		EpisodeStream:    "link_m3u8,stream_url,streamUrl,m3u8_url,m3u8Url,m3u8,video_url,videoUrl,hls_url,hlsUrl,hls,file,source,stream,url,src,link,play_url,playUrl",
		EpisodeEmbed:     "link_embed,embed_url,embedUrl,embed,iframe_url,iframeUrl,iframe,player_url,playerUrl,player",
		EpisodeSubtitles: "subtitles,tracks,captions",
	}
}

// WithDefaults fills any empty field mapping properties with defaults.
func (f FieldMapping) WithDefaults() FieldMapping {
	def := DefaultFieldMapping()
	orDefault := func(val, fallback string) string {
		if val == "" {
			return fallback
		}
		return val
	}
	return FieldMapping{
		ListItemsPath:      orDefault(f.ListItemsPath, def.ListItemsPath),
		ImageDomainPath:    orDefault(f.ImageDomainPath, def.ImageDomainPath),
		DetailMoviePath:    orDefault(f.DetailMoviePath, def.DetailMoviePath),
		DetailEpisodesPath: orDefault(f.DetailEpisodesPath, def.DetailEpisodesPath),
		ID:                 orDefault(f.ID, def.ID),
		Slug:               orDefault(f.Slug, def.Slug),
		Title:              orDefault(f.Title, def.Title),
		OriginalTitle:      orDefault(f.OriginalTitle, def.OriginalTitle),
		Description:        orDefault(f.Description, def.Description),
		Thumbnail:          orDefault(f.Thumbnail, def.Thumbnail),
		Backdrop:           orDefault(f.Backdrop, def.Backdrop),
		Year:               orDefault(f.Year, def.Year),
		Quality:            orDefault(f.Quality, def.Quality),
		Lang:               orDefault(f.Lang, def.Lang),
		Time:               orDefault(f.Time, def.Time),
		Director:           orDefault(f.Director, def.Director),
		Cast:               orDefault(f.Cast, def.Cast),
		Category:           orDefault(f.Category, def.Category),
		Country:            orDefault(f.Country, def.Country),
		TrailerURL:         orDefault(f.TrailerURL, def.TrailerURL),
		TMDBID:             orDefault(f.TMDBID, def.TMDBID),
		IMDbID:             orDefault(f.IMDbID, def.IMDbID),
		ServerName:         orDefault(f.ServerName, def.ServerName),
		ServerItems:        orDefault(f.ServerItems, def.ServerItems),
		EpisodeName:        orDefault(f.EpisodeName, def.EpisodeName),
		EpisodeStream:      orDefault(f.EpisodeStream, def.EpisodeStream),
		EpisodeEmbed:       orDefault(f.EpisodeEmbed, def.EpisodeEmbed),
		EpisodeSubtitles:   orDefault(f.EpisodeSubtitles, def.EpisodeSubtitles),
	}
}
