import { tagsOf, tagsText, usernamesOf } from "@app/tags";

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

describe("usernames", () => {
  it("reads them however they are typed, as the server keeps them", () => {
    expect(usernamesOf(" @Ada.Studio, bob_x  @ada.studio,,carol ")).toEqual([
      "ada.studio",
      "bob_x",
      "carol",
    ]);
    expect(usernamesOf("")).toEqual([]);
  });
});
