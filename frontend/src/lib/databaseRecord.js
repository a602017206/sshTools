import { parse, stringify } from 'lossless-json';

export function displayCell(original, edits, rowIndex, columnIndex) {
  const key = rowIndex + ':' + columnIndex;
  return Object.hasOwn(edits, key) ? edits[key] : original;
}

export function editRecordCell(edits, rowIndex, columnIndex, original, value) {
  const key = rowIndex + ':' + columnIndex;
  const next = { ...edits };
  if (original == null ? value == null : value != null && String(original) === String(value)) delete next[key];
  else next[key] = value;
  return next;
}

export function formatRecordJSON(text) {
  return stringify(parse(text), null, 2);
}
