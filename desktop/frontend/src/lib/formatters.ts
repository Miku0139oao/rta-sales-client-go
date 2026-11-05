const numbers = new Map<string, Intl.NumberFormat>();
export function numberFormatter(locale: string, options: Intl.NumberFormatOptions = {}): Intl.NumberFormat {
  const key = locale + ':' + JSON.stringify(Object.entries(options).sort(([a], [b]) => a.localeCompare(b)));
  let formatter = numbers.get(key);
  if (!formatter) { formatter = new Intl.NumberFormat(locale, options); if (numbers.size >= 64) numbers.delete(numbers.keys().next().value!); numbers.set(key, formatter); }
  return formatter;
}
