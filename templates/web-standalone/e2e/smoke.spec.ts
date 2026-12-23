import { expect, test } from "@playwright/test";

test("the home page shows its title and intro", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Gallery" })).toBeVisible();
  await expect(page.getByText("What this site is about, in one sentence.")).toBeVisible();
});
