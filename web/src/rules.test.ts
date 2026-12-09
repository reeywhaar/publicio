import { counts, cropTo, ratio, shape } from "@app/rules";
import type { Limits } from "@app/api/types";

const limits: Limits = {
  caption: 2200,
  hashtags: 30,
  mentions: 20,
  altText: 1000,
  mediaMin: 1,
  mediaMax: 20,
  ratioMin: 0.8,
  ratioMax: 1.91,
};

describe("counts", () => {
  it("counts hashtags and mentions as Instagram does, and an address as neither", () => {
    expect(
      counts("Coffee #morning #café with @ana.b, write to me@example.com"),
    ).toEqual({ characters: 58, hashtags: 2, mentions: 1 });
  });

  it("counts an emoji as one character", () => {
    expect(counts("👋🏽").characters).toBe(2);
    expect(counts("☕").characters).toBe(1);
  });
});

describe("shape", () => {
  it("is the cover's, within 4:5 to 1.91:1, as the server cuts it", () => {
    expect(shape(limits, 1080, 1080)).toBe(1);
    expect(shape(limits, 1440, 2793)).toBe(0.8);
    expect(shape(limits, 3000, 1000)).toBe(1.91);
    expect(cropTo(1440, 2793, 0.8)).toEqual([1440, 1800]);
    expect(cropTo(3000, 1000, 1.91)).toEqual([1910, 1000]);
    expect(cropTo(1080, 1350, 0.8)).toEqual([1080, 1350]);
    expect(cropTo(1080, 1080, 0.8)).toEqual([864, 1080]);
  });

  it("says a shape the way it is known", () => {
    expect(ratio(1080, 1350)).toBe("4:5");
    expect(ratio(1080, 1080)).toBe("1:1");
    expect(ratio(1080, 1920)).toBe("1:1.78");
  });
});
