import type { Limits } from "@app/api/types";

/**
 * What a platform takes, counted as the server counts it, so a caption says how much room is
 * left while it is typed. The server checks again on queuing, and its word is the one that holds.
 */

const hashtag = /(?:^|[^\p{L}\p{N}_&])#[\p{L}\p{N}_]+/gu;
const mention = /(?:^|[^\p{L}\p{N}_.])@[\p{L}\p{N}_.]+/gu;

export type Counts = { characters: number; hashtags: number; mentions: number };

export function counts(caption: string): Counts {
  return {
    characters: [...caption].length,
    hashtags: caption.match(hashtag)?.length ?? 0,
    mentions: caption.match(mention)?.length ?? 0,
  };
}

/**
 * The shape, width over height, a post's pictures are published in: the cover's, brought within
 * what the platform takes. The server cuts every picture to it, as this says.
 */
export function shape(limits: Limits, coverWidth: number, coverHeight: number) {
  if (!coverHeight) return 1;
  return Math.min(
    Math.max(coverWidth / coverHeight, limits.ratioMin),
    limits.ratioMax,
  );
}

/** The size of a picture's middle in a shape: its own, when it is in it already. */
export function cropTo(
  width: number,
  height: number,
  to: number,
): [number, number] {
  const r = width / height;
  if (r > to * 1.005) {
    return [Math.max(1, Math.round(height * to)), height];
  }
  if (r < to / 1.005) {
    return [width, Math.max(1, Math.round(width / to))];
  }
  return [width, height];
}

/** A ratio as it is said: 4:5, 1.91:1. */
export function ratio(width: number, height: number): string {
  const r = width / height;
  if (Math.abs(r - 0.8) < 0.01) return "4:5";
  if (Math.abs(r - 1) < 0.01) return "1:1";
  return r >= 1 ? `${r.toFixed(2)}:1` : `1:${(1 / r).toFixed(2)}`;
}
