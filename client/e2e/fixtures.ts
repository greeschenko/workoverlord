import { expect, request, test as base, type APIRequestContext } from "@playwright/test";

// Worker-scoped API context. `beforeAll` cannot reuse the test-scoped
// `request` fixture, and manually creating/disposing contexts in every spec
// is boilerplate; this gives each worker one context for seeding and
// asserting server state.
export const test = base.extend<{}, { api: APIRequestContext }>({
  api: [
    async ({}, use, workerInfo) => {
      const ctx = await request.newContext({
        baseURL: workerInfo.project.use.baseURL as string,
      });
      await use(ctx);
      await ctx.dispose();
    },
    { scope: "worker" },
  ],
});

export { expect };
