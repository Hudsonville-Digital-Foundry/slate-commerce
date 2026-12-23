# Product images and CDNs

Slate makes smaller WebP versions of every product image, so that a phone doesn't download a photo made for a large screen. The images are on your server, or in a storage bucket with a CDN in front of it.

## Sizes

When you upload or import an image, Slate makes versions that are 200, 400, 800, 1200 and 2000 pixels wide, up to the width of the image. It turns photos upright and converts their colors for the web. The Astro starter, the WordPress plugin, the checkout and the admin use these versions.

- The original is kept, and anyone can download it. Slate removes what the camera wrote in JPEG, PNG and WebP images, such as the place and time of the photo. The picture keeps its quality and colors.
- Slate doesn't remove such details from GIF and AVIF images. Do that yourself before you upload them.
- GIF and AVIF images, animations, and images of more than 50 megapixels are shown as they are.
- Images on other websites have no smaller versions. `./slate images:copy` copies them into your store and makes them.

To do all this for images that you added before Slate did, run:

```shell
./slate images:process
```

This changes the originals on your server, so make a [backup](updating.md#backups) first if you want to keep what the camera wrote. Images that no product has anymore stay as they are. If a CDN already kept the old files, clear its cache.

A site that is built ahead of time shows them after you [build it again](hosting.md#showing-new-products). In a storefront of your own, use the [`sources` of each image](storefront-api.md#images).

## Using a bucket and a CDN

You don't need this to start. It takes the work of sending images off your server, and shoppers far away get them faster. Slate works with Amazon S3 and services that are compatible with it, such as Cloudflare R2, DigitalOcean Spaces and MinIO.

1. Make a bucket for this store alone.
2. Put a CDN in front of it that lets anyone read the files, on a domain such as `images.example.com`. For R2, connect a custom domain to the bucket. For S3, use CloudFront.
3. Make a key that can read, write and delete files in this bucket only.
4. Add the settings to `.env`:

   ```ini
   AWS_BUCKET=my-shop-images
   AWS_URL=https://images.example.com
   AWS_ACCESS_KEY_ID=...
   AWS_SECRET_ACCESS_KEY=...
   AWS_DEFAULT_REGION=us-east-1
   ```

   | Setting | |
   | :-- | :-- |
   | `AWS_URL` | The CDN's address. Without it, shoppers get images from the bucket itself, which then has to be public. |
   | `AWS_DEFAULT_REGION` | The bucket's region. `auto` for R2. |
   | `AWS_ENDPOINT` | The service's address, such as `https://<account>.r2.cloudflarestorage.com`. Leave it out for Amazon S3. |
   | `AWS_USE_PATH_STYLE_ENDPOINT` | `true` for services that need it, such as MinIO |

5. Restart Slate, then move the images you have:

   ```shell
   ./slate restart
   ./slate images:process
   ```

   This first checks that Slate can write to the bucket and that the CDN shows the file. If not, it says what is wrong and moves nothing. If it stops halfway, run it again.

6. Build your shop again, so that its pages use the CDN.

New images go to the bucket from then on. The old addresses of images keep working, because Slate gets the files from the bucket.

Files never change once they are stored, so let the CDN and browsers keep them for as long as they can, such as a year. Slate doesn't set this on the files. Set it at the CDN.

> [!NOTE]
> Only product images go to the bucket. The [files that you sell](products.md#selling-downloads) and your site stay on your server.

## Backups

`./slate backup` doesn't include what is in the bucket. Turn on versioning at your storage service if it has that, or copy the bucket somewhere else now and then.

`images:process` leaves the files it moved on your server, in `storage/app/public/products`. You can delete them once your shop shows the images from the CDN.

## Going back

Copy the bucket's `products` folder to `storage/app/public/products`, remove `AWS_BUCKET` from `.env` and restart Slate. To move to another bucket, copy the folder there and change the settings.
