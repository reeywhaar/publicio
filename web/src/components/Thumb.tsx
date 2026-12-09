/**
 * A picture, or a video's first frame, filling its box. A video loads only what it needs to show
 * that frame, and does not play.
 */
export function Thumb({
  url,
  video,
  alt,
  lazy,
  className,
}: {
  url: string;
  video: boolean;
  alt: string;
  /** Loaded as it comes into view, for a long list. */
  lazy?: boolean;
  className?: string;
}) {
  return video ? (
    <video
      // A moment in: the very first frame of many videos is black.
      src={`${url}#t=0.1`}
      muted
      playsInline
      preload="metadata"
      aria-label={alt || undefined}
      className={className}
    />
  ) : (
    <img
      src={url}
      alt={alt}
      loading={lazy ? "lazy" : undefined}
      draggable={false}
      className={className}
    />
  );
}
