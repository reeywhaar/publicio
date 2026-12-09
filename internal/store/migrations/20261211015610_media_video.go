package migrations

// Media is a picture or a video: a story's may be either, and a reel's is a video. A picture is
// kept as a JPEG; a video as it was uploaded, MP4 or QuickTime, which mime says, with its length.
var mediaVideo = Migration{
	Name: "20261211015610_media_video",
	Up: exec(`
ALTER TABLE media ADD COLUMN kind TEXT NOT NULL DEFAULT 'image';
ALTER TABLE media ADD COLUMN mime TEXT NOT NULL DEFAULT 'image/jpeg';
ALTER TABLE media ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;
`),
}
