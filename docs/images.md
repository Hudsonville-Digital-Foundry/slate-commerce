# Product images, videos, and CDNs

Slate makes smaller WebP versions of every product image, so that a phone doesn't download a photo made for a large screen. It also converts videos and animations to files that play everywhere. The files are on your server, or in a storage bucket with a CDN in front of it.

## Sizes

When you upload or import an image, Slate makes versions that are 200, 400, 800, 1200, and 2000 pixels wide, up to the width of the image. It turns photos upright and converts their colors for the web. The Astro starter, the WordPress plugin, the checkout, and the admin use these versions.

- The original is kept, and anyone can download it. Slate removes what the camera wrote in JPEG, PNG, and WebP images, such as the place and time of the photo. The picture keeps its quality and colors.
- Slate doesn't remove such details from GIF and AVIF images. Do that yourself before you upload them.
- GIFs that move get [smaller versions in the background](#videos-and-animations). Other GIFs, AVIF images, animated PNG and WebP images, and images of more than 50 megapixels are shown as they are.
- Images on other websites have no smaller versions. `./slate images:copy` copies them into your store and makes them.

To do all this for images that you added before Slate did, run:

```shell
./slate images:process
```

GIFs that move take longer, and are converted in the background after that. The command changes the originals on your server, so make a [backup](updating.md#backups) first if you want to keep what the camera wrote. Images that no product has anymore stay as they are. If a CDN already kept the old files, clear its cache.

A site that is built ahead of time shows them after you [build it again](hosting.md#showing-new-products). In a storefront of your own, use the [`sources` of each image](storefront-api.md#images).

## Videos and animations

Converting a video takes a lot of work, so Slate does it in the background, one file at a time, on half of the processor, and after everything else. The product's page in the admin shows how far it is. If Slate restarts halfway, it starts that file again.

- **Videos** become MP4 files that are 1080 and 720 pixels on the shorter side, or less if the video is smaller. Phones get the small one. Nothing downloads until a shopper plays it, unless the video plays by itself.
- **GIFs** get smaller versions that still move, as WebP. The original is kept.
- The video that you uploaded is deleted once it is converted, so keep your own copy. What the camera wrote in it, such as the place, isn't in the converted files.
- A video that no product has had for 30 days is deleted.
- If a video fails, the product's page says why. **Try again** starts over.

Slate uses [ffmpeg](https://ffmpeg.org) for this. The Docker image has it. If you run Slate [without Docker](install.md#from-source), install it yourself.

## Using a bucket and a CDN

You don't need this to start. It takes the work of sending images off your server, and shoppers far away get them faster. Slate works with Amazon S3 and services that are compatible with it, such as Cloudflare R2, DigitalOcean Spaces, and MinIO.

1. Make a bucket for this store alone.
2. Put a CDN in front of it that lets anyone read the files, on a domain such as `images.example.com`. For R2, connect a custom domain to the bucket. For S3, use CloudFront.
3. Make a key that can read, write, and delete files in this bucket only.
4. In the admin, open **System**, then **Image storage**, and choose your service. Only owners can, and people with a role that manages modules.
5. Fill in the form:

   | Field | |
   | :-- | :-- |
   | **Bucket** | Its name |
   | **Address of the service** | Your service calls it the endpoint. For R2 it looks like `https://<account>.r2.cloudflarestorage.com`. Amazon S3 doesn't need one. |
   | **Region** | Where the bucket is, such as `us-east-1`. R2 doesn't need one. |
   | **Public address** | The CDN's address. Without it, shoppers get images from the bucket itself, which then has to be public. |
   | **Access key ID** and **Secret access key** | The key from step 3. Slate encrypts them, and never shows the secret one again. On a server at Amazon with an IAM role, leave both empty. |

6. Choose **Try it and save**. Slate puts a small file in the bucket, looks at it through the public address, and deletes it. If any of that fails, it tells you what went wrong and nothing changes.
7. Choose **Move them to the bucket** to bring the images and videos you already have. That happens in the background, and shoppers keep seeing them. If your server restarts halfway, it carries on afterwards.
8. Build your shop again, so that its pages use the CDN.

New images and videos go to the bucket from the moment you save, and a video waits on your server until it is converted. The old addresses of images keep working, because Slate gets the files from the bucket.

Let the CDN pass on requests for a part of a file, which most do by themselves. Safari needs that to play videos.

Files never change once they are stored, so let the CDN and browsers keep them for as long as they can, such as a year. Slate doesn't set this on the files. Set it at the CDN.

> [!NOTE]
> Only product images and videos go to the bucket. The [files that you sell](products.md#selling-downloads) and your site stay on your server.

## Backups

`./slate backup` doesn't include what is in the bucket. Turn on versioning at your storage service if it has that, or copy the bucket somewhere else now and then.

Slate leaves the images it moved on your server, in `storage/app/public/products`. You can delete them once your shop shows the images from the CDN.

## Going back

Open **Image storage**, choose **On this server**, and save. Then choose **Move them to your server**. Keep the bucket until that's done, because shoppers still get their images from it.

To move to another bucket, copy the `products` folder there first, and then change the settings. Slate checks that your images are in the new one before it switches.

## Settings in `.env`

You can also put the bucket in [Slate's settings on the server](configuration.md), which used to be the only way. Those settings count until you save **Image storage** in the admin. After that, Slate only looks at what you saved there.

```ini
AWS_BUCKET=my-shop-images
AWS_URL=https://images.example.com
AWS_ACCESS_KEY_ID=...
AWS_SECRET_ACCESS_KEY=...
AWS_DEFAULT_REGION=us-east-1
```

| Setting | |
| :-- | :-- |
| `AWS_URL` | The public address |
| `AWS_DEFAULT_REGION` | The region. `auto` for R2. |
| `AWS_ENDPOINT` | The address of the service. Leave it out for Amazon S3. |
| `AWS_USE_PATH_STYLE_ENDPOINT` | `true` for services that need it, such as MinIO |

Run `./slate restart` after a change, and `./slate images:process` to move the images you have. `./slate storage:show` says where images go now, and which settings Slate uses.

If you ever [go back](updating.md#going-back) to a version of Slate from before this page was in the admin, it only knows the settings in `.env`. So `./slate rollback` stops when your images are in a bucket that isn't there yet, or when `.env` names another one. Fill in the bucket you use now, and run it again.
