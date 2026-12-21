import type { Page } from "@playwright/test";
import { test, expect } from "./fixture";

test.use({
  launchOptions: { channel: process.env.ZLIB_BROWSER || undefined },
  locale: "en-US",
  reducedMotion: "reduce",
});

async function catalog(page: Page) {
  await page.route("**/api/v1/settings", async (route) => {
    if (route.request().method() !== "GET") return route.continue();
    const response = await route.fetch();
    await route.fulfill({
      json: { ...(await response.json()), signedIn: true },
    });
  });
  await page.route("**/api/v1/profile", (route) =>
    route.fulfill({ json: { name: "Reader" } }),
  );
  await page.route("**/api/v1/favorites/ids", (route) =>
    route.fulfill({ json: { added: [], hidden: [] } }),
  );
  const searches: Record<string, string>[] = [];
  await page.route("**/api/v1/books/search?*", (route) => {
    const params = Object.fromEntries(
      new URL(route.request().url()).searchParams,
    );
    searches.push(params);
    return route.fulfill({
      json: {
        books: [{ id: "17:fixture", name: params.q + " Atlas" }],
        page: Number(params.page),
        total_pages: 3,
      },
    });
  });
  return searches;
}

test("quick formats fit a narrow phone and the last choice remains operable", async ({
  page,
  signedIn: base,
}) => {
  const searches = await catalog(page);
  await page.setViewportSize({ width: 320, height: 640 });
  await page.goto(base + "/search?q=River");
  const formats = page.getByRole("button", { name: "TXT", exact: true });
  await expect(page.getByRole("article")).toBeVisible();
  await expect(formats).toBeInViewport({ ratio: 1 });
  await formats.click();
  await expect(formats).toHaveAttribute("aria-pressed", "true");
  await expect.poll(() => searches.at(-1)?.format).toBe("txt");
});

test("quick filters submit the visible query once and Back restores the original search", async ({
  page,
  signedIn: base,
}) => {
  const searches = await catalog(page);
  const original = base + "/search?q=River&language=english&page=2";
  await page.goto(original);
  const query = page.getByLabel("Search query");
  const epub = page.getByRole("button", { name: "EPUB", exact: true });
  await expect(
    page.getByRole("article", { name: "River Atlas" }),
  ).toBeVisible();
  await query.fill("Coast");
  await epub.click();
  await expect.poll(() => searches.length).toBe(2);
  expect(searches[1]).toMatchObject({
    q: "Coast",
    format: "epub",
    language: "english",
    page: "1",
  });
  await expect(
    page.getByRole("article", { name: "Coast Atlas" }),
  ).toBeVisible();
  await page.goBack();
  await expect(page).toHaveURL(original);
  await expect(query).toHaveValue("River");
  await expect(epub).toHaveAttribute("aria-pressed", "false");
  await expect(
    page.getByRole("article", { name: "River Atlas" }),
  ).toBeVisible();
});

test("advanced edits are one search and one history entry, including sort and year presets", async ({
  page,
  signedIn: base,
}) => {
  const searches = await catalog(page);
  const original = base + "/search?q=River&advanced=1&page=2&format=pdf";
  await page.goto(original);
  const query = page.getByLabel("Search query");
  const panel = page.locator(".adv-filters-panel");
  const button = (name: string) =>
    panel.getByRole("button", { name, exact: true });
  await expect(
    page.getByRole("article", { name: "River Atlas" }),
  ).toBeVisible();
  await query.fill("Coast");
  await button("EPUB").click();
  await button("English").click();
  await button("2010–2019").click();
  await page.getByLabel("Exact phrase match").check();
  await page.getByLabel("Sort order").selectOption("popular");
  await button("50").click();
  await page.getByLabel("To year").fill("2009");
  await button("Apply filters").click();
  await expect(page.getByRole("alert")).toContainText("From year");
  expect(searches).toHaveLength(1);
  await expect(page).toHaveURL(original);
  await expect(
    page.getByRole("status").filter({ hasText: "River" }),
  ).toBeVisible();
  await page.getByLabel("To year").fill("2020");
  await button("Apply filters").click();
  await expect(
    page.getByRole("article", { name: "Coast Atlas" }),
  ).toBeVisible();
  expect(searches).toHaveLength(2);
  expect(searches[1]).toEqual({
    q: "Coast",
    page: "1",
    format: "pdf,epub",
    language: "english",
    from: "2010",
    to: "2020",
    exact: "true",
    order: "popular",
    count: "50",
  });
  await page.goBack();
  await expect(page).toHaveURL(original);
  await expect(query).toHaveValue("River");
  await expect(button("PDF")).toHaveAttribute("aria-pressed", "true");
  await expect(button("EPUB")).toHaveAttribute("aria-pressed", "false");
  await expect(page.getByLabel("From year")).toHaveValue("");
  await expect(page.getByLabel("Exact phrase match")).not.toBeChecked();
});

test("Reset and panel toggles preserve the edited query until Search", async ({
  page,
  signedIn: base,
}) => {
  const searches = await catalog(page);
  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto(base + "/search?q=River&language=english&advanced=1");
  const query = page.getByLabel("Search query");
  const button = (name: string) =>
    page.getByRole("button", { name, exact: true });
  await expect(
    page.getByRole("article", { name: "River Atlas" }),
  ).toBeVisible();
  await query.fill("Coast");
  await button("Reset").click();
  await expect(button("2020+")).toBeVisible();
  await button("2020+").click();
  await button("Filters").click();
  await button("Filters").click();
  await expect(query).toHaveValue("Coast");
  await expect(page.getByLabel("From year")).toHaveValue("2020");
  await expect(button("Any language")).toHaveAttribute("aria-pressed", "true");
  expect(searches).toHaveLength(1);
  await button("Search").click();
  await expect(
    page.getByRole("article", { name: "Coast Atlas" }),
  ).toBeVisible();
  expect(searches).toHaveLength(2);
  expect(searches[1]).toMatchObject({ q: "Coast", language: "", from: "2020" });
});

function pauseWrite() {
  let release!: () => void;
  const pending = new Promise<void>((resolve) => {
    release = resolve;
  });
  return { pending, release };
}

test("saving defaults and toggling the theme wait for each other without losing edits", async ({
  page,
  signedIn: base,
}) => {
  const searches = await catalog(page);
  const theme = pauseWrite();
  const defaults = pauseWrite();
  await page.route(/\/api\/v1\/settings(\/theme)?$/, async (route) => {
    if (route.request().method() === "PATCH") await theme.pending;
    if (route.request().method() === "PUT") await defaults.pending;
    await route.fallback();
  });
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto(base + "/search?q=River&advanced=1");
  const query = page.getByLabel("Search query");
  const save = page.getByRole("button", { name: "Save as default" });
  const toggle = page.getByRole("button", { name: /Switch to .* mode/ });
  const year = page.getByLabel("From year");
  await expect(
    page.getByRole("article", { name: "River Atlas" }),
  ).toBeVisible();
  try {
    await query.fill("Coast");
    await year.fill("2019");
    await toggle.click();
    await expect(save).toBeDisabled();
    await page
      .locator(".adv-filters-panel")
      .getByRole("button", { name: "EPUB" })
      .click();
    theme.release();
    await expect(save).toBeEnabled();
    await save.click();
    await expect(toggle).toBeDisabled();
    await expect(save).toBeDisabled();
    await year.fill("2023");
    defaults.release();
    await expect(page.getByText("Search defaults saved")).toBeVisible();
    await expect(toggle).toBeEnabled();
    await expect(save).toBeEnabled();
    await expect(query).toHaveValue("Coast");
    await expect(year).toHaveValue("2023");
    expect(searches).toHaveLength(1);
    await page.goto(base + "/search?q=Bay");
    await expect(
      page.getByRole("article", { name: "Bay Atlas" }),
    ).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
    expect(searches.at(-1)).toMatchObject({
      q: "Bay",
      format: "epub",
      from: "2019",
    });
  } finally {
    theme.release();
    defaults.release();
  }
});

test("article keywords survive pagination and DOI detection is temporary", async ({
  page,
  signedIn: base,
}) => {
  const searches = await catalog(page);
  await page.goto(base + "/search?q=River&page=2");
  const query = page.getByLabel("Search query");
  const books = page.getByRole("button", { name: "Books", exact: true });
  const articles = page.getByRole("button", { name: "Articles", exact: true });
  await expect(
    page.getByRole("article", { name: "River Atlas" }),
  ).toBeVisible();
  expect(searches[0]).not.toHaveProperty("content_type");
  await articles.click();
  await expect(
    page.getByRole("status").filter({ hasText: "Page 1 of 3" }),
  ).toBeVisible();
  await expect
    .poll(() => searches.at(-1))
    .toMatchObject({
      q: "River",
      content_type: "article",
      page: "1",
    });
  await page.keyboard.press("ArrowRight");
  await expect
    .poll(() => searches.at(-1))
    .toMatchObject({
      content_type: "article",
      page: "2",
    });
  await books.click();
  await expect(books).toHaveAttribute("aria-pressed", "true");
  await query.fill("https://doi.org/10.1234/example");
  await expect(articles).toHaveAttribute("aria-pressed", "true");
  await query.press("Enter");
  await expect(
    page.getByRole("article", {
      name: "https://doi.org/10.1234/example Atlas",
    }),
  ).toBeVisible();
  await query.fill("River");
  await expect(books).toHaveAttribute("aria-pressed", "true");
});

test("article details, author links and recent searches keep the article catalog", async ({
  page,
  signedIn: base,
}) => {
  const searches = await catalog(page);
  await page.route("**/api/v1/settings", async (route) => {
    const res = await route.fetch();
    const settings = await res.json();
    settings.signedIn = true;
    settings.options.Format = "epub";
    await route.fulfill({ json: settings });
  });
  await page.route("**/api/v1/book/17*", (route) =>
    route.fulfill({
      json: {
        id: "17:fixture",
        content_type: "article",
        doi: "10.1234/sample",
        authors: ["One, A", "Two, B"],
      },
    }),
  );
  await page.goto(base + "/search?q=fixture");
  await page.getByRole("button", { name: "Next page" }).click();
  await expect
    .poll(() => searches.at(-1))
    .toMatchObject({ page: "2", format: "epub" });
  const query = page.getByLabel("Search query");
  await query.fill("doi:\u00a010.1234/sample");
  await query.press("Enter");
  await expect.poll(() => searches.at(-1)?.format).toBe("");
  const books = page.getByRole("button", { name: "Books", exact: true });
  await books.click();
  await expect
    .poll(() => searches.at(-1))
    .toMatchObject({ content_type: "book", format: "epub" });
  await page.getByRole("button", { name: "Articles", exact: true }).click();
  // Restoring the original query can reuse the cached response.
  await expect(
    page.getByRole("button", { name: "All", exact: true }),
  ).toHaveAttribute("aria-pressed", "true");
  await page.locator("article .book-open-btn").first().click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByText("Article details")).toBeVisible();
  await expect(
    dialog.getByText("10.1234/sample", { exact: true }),
  ).toBeVisible();
  await dialog.getByRole("link", { name: "Two, B" }).click();
  await expect
    .poll(() => searches.at(-1))
    .toMatchObject({ q: "Two, B", content_type: "article", format: "" });
  await page.goto(base + "/search");
  await page.getByRole("button", { name: "Two, B", exact: true }).click();
  await expect(page).toHaveURL(/content_type=article/);
  await page.getByRole("button", { name: "PDF", exact: true }).click();
  await expect
    .poll(() => searches.at(-1))
    .toMatchObject({ q: "Two, B", content_type: "article", format: "pdf" });
});
