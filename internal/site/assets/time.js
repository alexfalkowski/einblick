export const calendarFields = { month: "short", day: "2-digit" };
export const clockFields = { hour: "2-digit", minute: "2-digit", hourCycle: "h23" };
const utcOffsetFormatter = new Intl.DateTimeFormat("en", { timeZoneName: "longOffset" });

export function parseTimestamp(value) {
  // Normalize RFC 3339 fractions to the three digits used by Date.
  return new Date(value.replace(/\.(\d+)Z$/, (_, fraction) => `.${fraction.padEnd(3, "0").slice(0, 3)}Z`));
}

function utcOffset(date) {
  const offset = utcOffsetFormatter.formatToParts(date).find(({ type }) => type === "timeZoneName").value;
  return offset === "GMT" ? "UTC+00:00" : offset.replace("GMT", "UTC");
}

export function browserTimeZone() {
  const id = utcOffsetFormatter.resolvedOptions().timeZone;
  const fixed = id === "UTC" || id === "GMT" || id.startsWith("Etc/");
  const label = fixed
    ? utcOffset(new Date()).replace("UTC+00:00", "UTC")
    : id.split("/").at(-1).replaceAll("_", " ");
  return { id, label, fixed };
}

export function timeZoneAt(timeZone, date) {
  return timeZone.fixed ? timeZone.label : `${timeZone.label} (${utcOffset(date)})`;
}

export function detailTimeFormatter(language) {
  return new Intl.DateTimeFormat(language, {
    ...calendarFields,
    ...clockFields,
    year: "numeric",
    second: "2-digit",
    fractionalSecondDigits: 3,
  });
}

export function exactLocalTime(formatter, timeZone, timestamp) {
  // Intl formats milliseconds. Keep any additional digits from the original timestamp.
  const fraction = timestamp.match(/\.(\d+)Z$/)?.[1];
  const date = parseTimestamp(timestamp);
  const time = formatter.formatToParts(date)
    .map(({ type, value }) => type === "fractionalSecond" && fraction ? fraction : value)
    .join("");
  return `${time} ${timeZoneAt(timeZone, date)}`;
}

export function localizeResultTimes(results) {
  const times = results.querySelectorAll("time[data-display-time]");
  if (!times.length) {
    return;
  }
  const rowTime = new Intl.DateTimeFormat(results.lang, {
    ...calendarFields,
    ...clockFields,
    second: "2-digit",
  });
  const detailTime = detailTimeFormatter(results.lang);
  const timeZone = browserTimeZone();
  for (const time of times) {
    const rounded = time.dataset.displayTime;
    time.textContent = rounded
      ? exactLocalTime(detailTime, timeZone, rounded)
      : rowTime.format(parseTimestamp(time.dateTime));
    time.tabIndex = 0;
    time.setAttribute("aria-description", exactLocalTime(detailTime, timeZone, time.dateTime));
  }
  for (const time of results.querySelectorAll(".details-timing time")) {
    time.textContent = exactLocalTime(detailTime, timeZone, time.dateTime);
  }
}
