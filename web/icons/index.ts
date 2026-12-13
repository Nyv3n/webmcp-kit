/*
 * The kit's icon set: Lucide 1.89.0 drawing data (ISC; some icons derive from Feather, MIT) plus a few
 * icons drawn by hand in the same style. Notices: docs/third-party-notices.md. Each entry lists child
 * shapes of a 24 x 24 outline icon; the Icon component supplies viewBox, stroke and size. Only the tags
 * and geometry attributes below occur; the design checker refuses anything else.
 */
import data from './icons.json';

export type ShapeTag = 'path' | 'circle' | 'rect' | 'line' | 'polyline' | 'polygon' | 'ellipse';
export type Shape = readonly [tag: ShapeTag, attrs: Readonly<Record<string, string>>];
/** An icon entry: the shapes of one icon (also the shape of an app logo). */
export type Icon = readonly Shape[];
/** Alias of Icon for the package root, where Icon names the component. */
export type IconEntry = Icon;
export type IconName = keyof typeof data;

export const icons = data as unknown as Readonly<Record<IconName, Icon>>;

/** isIconName reports whether a string names an icon of the set. */
export function isIconName(name: string): name is IconName {
  return Object.hasOwn(icons, name);
}
