// Only export new icon sizes from the approved artwork, never from a theme.
// Run locally with sharp; production builds use the checked-in assets.
const fs = require('node:fs');
const path = require('node:path');
const { createHash } = require('node:crypto');
const sharp = require('sharp');
const root = path.resolve(__dirname, '../..');
const web = path.join(root, 'metar-frontend/production/src');
const mobile = path.join(root, 'mobile');
const mark = path.join(__dirname, 'brand-original.jpg');

// A PNG entry per size; the ICO directory uses zero for 256px.
async function favicon(sizes) {
  const directory = Buffer.alloc(6 + sizes.length * 16);
  directory.writeUInt16LE(1, 2);
  directory.writeUInt16LE(sizes.length, 4);
  const entries = [directory];
  let offset = directory.length;
  for (const [i, size] of sizes.entries()) {
    // Match the directory's 32 bits per pixel without altering the white background.
    const png = await sharp(mark).resize(size, size, { fastShrinkOnLoad: false }).ensureAlpha().png().toBuffer();
    const start = 6 + i * 16;
    directory[start] = directory[start + 1] = size % 256;
    directory.writeUInt16LE(1, start + 4);
    directory.writeUInt16LE(32, start + 6);
    directory.writeUInt32LE(png.length, start + 8);
    directory.writeUInt32LE(offset, start + 12);
    entries.push(png);
    offset += png.length;
  }
  return Buffer.concat(entries);
}

async function main() {
  const args = process.argv.slice(2);
  if (args.length && (args.length !== 1 || args[0] !== '--favicon-only')) {
    throw new Error('Usage: node export-brand.cjs [--favicon-only]');
  }
  const ico = await favicon([16, 32, 48, 64, 128, 256]);
  const version = createHash('sha256').update(ico).digest('hex').slice(0, 12);
  // The native plugin and VitePress build separately from the community shell.
  const updates = [
    'services/forum-plugin/user-center-pulse/native-favicon.js',
    'sites/blog/docs/.vitepress/config.mts',
  ].map(file => {
    const target = path.join(root, file);
    const source = fs.readFileSync(target, 'utf8');
    const revision = /metar-m-[a-f0-9]{12}\.ico/g;
    if (source.match(revision)?.length !== 1) throw new Error(`Missing or duplicate favicon in ${file}`);
    return [target, source.replace(revision, `metar-m-${version}.ico`)];
  });
  fs.writeFileSync(path.join(web, 'favicon.ico'), ico);
  for (const [target, source] of updates) fs.writeFileSync(target, source);
  if (args.includes('--favicon-only')) return;
  fs.copyFileSync(mark, path.join(web, 'images/brand-logo.jpg'));
  // The original app artwork fits a 728px square on an opaque 1024px canvas.
  const flat = await sharp(mark)
    .resize(728)
    .extend({ top: 148, right: 148, bottom: 148, left: 148, background: '#fff' })
    .png()
    .toBuffer();
  await sharp(flat).resize(384).png().toFile(path.join(mobile, 'assets/brand.png'));
  for (const [density, size] of Object.entries({
    mdpi: 48,
    hdpi: 72,
    xhdpi: 96,
    xxhdpi: 144,
    xxxhdpi: 192,
  })) {
    await sharp(flat)
      .resize(size)
      .png()
      .toFile(path.join(mobile, `android/app/src/main/res/mipmap-${density}/ic_launcher.png`));
  }
  for (const group of ['AppIcon.appiconset', 'LaunchImage.imageset']) {
    const dir = path.join(mobile, 'ios/Runner/Assets.xcassets', group);
    const { images } = JSON.parse(fs.readFileSync(path.join(dir, 'Contents.json'), 'utf8'));
    for (const { filename, size, scale } of images) {
      if (!filename) continue;
      const px = Math.round(parseFloat(size || '96') * parseFloat(scale));
      await sharp(flat)
        .resize(px)
        .png()
        .toFile(path.join(dir, filename));
    }
  }
}
main().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
