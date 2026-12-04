// Privacy-friendly analytics with Umami (https://umami.is): no cookies, so no
// consent banner. It is off unless both variables are set at build time:
//
//   PUBLIC_UMAMI_SRC         the tracker script, e.g. https://stats.example.com/script.js
//   PUBLIC_UMAMI_WEBSITE_ID  the website's ID from the Umami dashboard
//
// Buttons and links that matter carry a `data-umami-event` name, which Umami
// counts as a click without any extra script.

export const umami = {
  src: import.meta.env.PUBLIC_UMAMI_SRC as string | undefined,
  websiteId: import.meta.env.PUBLIC_UMAMI_WEBSITE_ID as string | undefined,
};

export const analyticsOn = Boolean(umami.src && umami.websiteId);

/** Attributes that name a click for Umami, with optional details. */
export function track(event?: string, data: Record<string, string> = {}): Record<string, string> {
  if (!event) return {};
  const attrs: Record<string, string> = { 'data-umami-event': event };
  for (const [k, v] of Object.entries(data)) attrs[`data-umami-event-${k}`] = v;
  return attrs;
}
