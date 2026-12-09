import { tagsOf, tagsText } from "@app/tags";

describe("tags", () => {
  it("reads a field of tags as the server keeps them", () => {
    expect(tagsOf(" Spring  Sale, launch,,LAUNCH , ")).toEqual([
      "spring sale",
      "launch",
    ]);
    expect(tagsOf("")).toEqual([]);
  });

  it("writes them back as they would be typed", () => {
    expect(tagsText(["spring sale", "launch"])).toBe("spring sale, launch");
    expect(tagsOf(tagsText(["spring sale", "launch"]))).toEqual([
      "spring sale",
      "launch",
    ]);
  });
});
