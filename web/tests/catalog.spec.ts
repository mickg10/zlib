import { expect, test } from "@playwright/test";
import { formatSynopsis, isDOI } from "../src/lib/catalog";

test("synopses preserve paragraphs and decode each text fragment independently", () => {
  expect(
    formatSynopsis(
      '<p title="A > B">First&nbsp;<b>line</b><br/>2 < 3 and 4 > 1</p>' +
        "<div>Use &lt;br&gt; &amp; &#x2014; &#39;quotes&#39;</div>" +
        "&am<i></i>p;\r\nLast line",
    ),
  ).toEqual([
    "First line",
    "2 < 3 and 4 > 1",
    "Use <br> & — 'quotes'",
    "&amp;",
    "Last line",
  ]);
});

test("synopses distinguish quoted attributes and comments from comparisons", () => {
  expect(
    formatSynopsis(
      '<p title="2 < 3">First</p>' +
        "<!-- author's note -->Text<br title='3 > 2 and 2 < 3'>" +
        "a < b and c > d",
    ),
  ).toEqual(["First", "Text", "a < b and c > d"]);
});

test("DOI detection recognizes resolver paths and Unicode whitespace", () => {
  expect(isDOI("doi:\u00a010.1234/sample")).toBe(true);
  expect(isDOI("https://doi.org/10.1234%2FAb(1)/c+2?ref=test#section")).toBe(
    true,
  );
  expect(isDOI("10.1234/a\u00a0b")).toBe(false);
  expect(isDOI("https://doi.org/10.1234/%zz")).toBe(false);
});
