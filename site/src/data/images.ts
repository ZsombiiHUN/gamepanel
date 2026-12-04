// Screenshots in several widths, so phones don't download the 2880px
// originals. Astro resizes them at build time.
import { getImage } from 'astro:assets';
import type { ImageMetadata } from 'astro';
import backupsSrc from '../assets/screenshots/backups-dark.webp';
import consoleSrc from '../assets/screenshots/console-dark.webp';
import filesSrc from '../assets/screenshots/files-dark.webp';
import nodesSrc from '../assets/screenshots/nodes-dark.webp';

export interface Shot { src: string; srcSet: string; width: number; height: number }

const widths = [640, 960, 1280, 1600, 2400];

async function shot(img: ImageMetadata): Promise<Shot> {
  const r = await getImage({ src: img, widths, format: 'webp', quality: 82 });
  return { src: r.src, srcSet: r.srcSet.attribute, width: img.width, height: img.height };
}

export const shots = {
  console: await shot(consoleSrc),
  files: await shot(filesSrc),
  backups: await shot(backupsSrc),
  nodes: await shot(nodesSrc),
};
