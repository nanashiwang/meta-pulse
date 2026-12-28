// Run locally with sharp when the mark changes. No Node dependency at build time.
const fs = require('node:fs');
const path = require('node:path');
const { createHash } = require('node:crypto');
const sharp = require('sharp');
const root = path.resolve(__dirname, '../..');
const web = path.join(root, 'metar-frontend/production/src');
const mobile = path.join(root, 'mobile');
const mark = path.join(__dirname, 'social-mark.svg');

// A PNG entry per size; the ICO directory uses zero for 256px.
async function favicon(sizes) {
  const directory = Buffer.alloc(6 + sizes.length * 16);
  directory.writeUInt16LE(1, 2);
  directory.writeUInt16LE(sizes.length, 4);
  const entries = [directory];
  let offset = directory.length;
  for (const [i, size] of sizes.entries()) {
    const png = await sharp(mark).resize(size).png().toBuffer();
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
  const ico = await favicon([16, 32, 48, 64, 128, 256]);
  fs.writeFileSync(path.join(web, 'favicon.ico'), ico);
  const version = createHash('sha256').update(ico).digest('hex').slice(0, 12);
  const plugin = path.join(root, 'services/forum-plugin/user-center-pulse/native-favicon.js');
  fs.writeFileSync(
    plugin,
    fs.readFileSync(plugin, 'utf8').replace(/favicon\.ico\?v=[a-f0-9]{12}/, `favicon.ico?v=${version}`)
  );
  await sharp(mark)
    .flatten({ background: '#fff' })
    .jpeg({ quality: 97, chromaSubsampling: '4:4:4' })
    .toFile(path.join(web, 'images/brand-logo.jpg'));
  await sharp(mark).resize(384).png().toFile(path.join(mobile, 'assets/brand.png'));
  // Leave room for home-screen masks and keep iOS store icons opaque.
  const appIcon = sharp(mark)
    .resize(822)
    .extend({ top: 101, right: 101, bottom: 101, left: 101, background: '#fff' })
    .flatten({ background: '#fff' });
  const flat = await appIcon.png().toBuffer();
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
      await sharp(size ? flat : mark)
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
