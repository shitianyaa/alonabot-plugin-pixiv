// Package artwork declares the free image service that other plugins can call.
package artwork

import "github.com/AlonaBot/AlonaBot/sdk/rpc"

// PluginID identifies the plugin that provides the service.
const PluginID = "alonabot-plugin-pixiv"

// Target is the service target. Look for it in rpc.Discover to see whether the plugin is available.
const Target = PluginID + "/artwork"

// Get returns one all-ages portrait artwork that follows the content rules of
// the calling chat. It never charges the user. No match returns errcode.NotFound.
var Get = rpc.JSON[Request, Response](Target)

// Request selects a new artwork, or reloads Previous when it is set.
type Request struct {
	Tags     string     `json:"tags"`     // Space separated, all must match. Empty picks at random.
	Exclude  []string   `json:"exclude"`  // Artwork IDs to skip.
	Previous *Reference `json:"previous"` // Checked against the current rules before it is downloaded again.
}

// Reference holds everything needed to check and download an artwork again.
// Store it as is and pass it back in Request.Previous.
type Reference struct {
	PID    string   `json:"pid"`
	Page   int      `json:"page"`
	Title  string   `json:"title"`
	Author string   `json:"author"`
	URL    string   `json:"url"`
	Source string   `json:"source"`
	Tags   []string `json:"tags"`
	AI     bool     `json:"ai"`
	Manga  bool     `json:"manga"`
}

// Response carries the artwork and a media token that only the caller can read.
//
//	media.Open(ctx, message.MediaSource{MediaRef: response.Media})
type Response struct {
	Artwork Reference `json:"artwork"`
	Media   string    `json:"media"`
}
