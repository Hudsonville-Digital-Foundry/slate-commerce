package images

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/hudsonville-digital-foundry/slate-commerce/models"
	"github.com/hudsonville-digital-foundry/slate-commerce/recent"
)

// Saved is what the settings are called among those of modules, where they are
// encrypted and versions from before this ignore them.
const Saved = "storage"

// Bucket is S3-compatible storage for files that anyone may see.
type Bucket struct {
	Name string `json:"name"`
	// URL is where browsers get the files, such as a CDN. Without it, they get
	// them from the bucket itself.
	URL string `json:"url"`
	// Endpoint is the address of the service, or empty for Amazon S3.
	Endpoint  string `json:"endpoint"`
	Region    string `json:"region"`
	PathStyle bool   `json:"path_style"`
	// AccessKey and SecretKey are empty when the server has a role at Amazon.
	AccessKey string `json:"access_key"`
	SecretKey string `json:"-"`
}

// Settings say where new images and videos go.
type Settings struct {
	// UsesBucket is false when they stay on the server. There can still be a
	// bucket then, with files from before.
	UsesBucket bool
	Bucket     Bucket
	// InEnv says that nobody saved them in the admin, so the environment counts.
	InEnv bool
}

// Problem is something about the settings that staff have to correct.
type Problem struct{ Field, Message string }

func (p *Problem) Error() string { return p.Message }

// Package keeps the settings and the connection to the bucket at hand.
type Package struct{}

func (Package) Register(app *laravel.Registrar) error {
	laravel.Builder[connection](app)

	return nil
}

type connection struct {
	settings recent.Value[Settings]

	mu     sync.Mutex
	bucket Bucket
	disk   *storage.Disk
}

// Load reads the settings.
func Load(ctx context.Context) (Settings, error) {
	return laravel.ServicesOf[*connection](ctx).settings.Get(func() (Settings, error) { return readSettings(ctx) })
}

func readSettings(ctx context.Context) (Settings, error) {
	row, err := model.Query[models.ModuleInstall]().WhereEq("module", Saved).First(ctx)
	if db.IsNotFound(err) {
		b := bucketInEnv(ctx)

		return Settings{UsesBucket: b.Name != "", Bucket: b, InEnv: true}, nil
	}
	if err != nil {
		return Settings{}, err
	}

	values := row.Settings.Value

	return Settings{UsesBucket: row.Enabled, Bucket: Bucket{
		Name: values["name"], URL: values["url"], Endpoint: values["endpoint"], Region: values["region"], PathStyle: values["path_style"] == "true",
		AccessKey: values["access_key"], SecretKey: values["secret_key"],
	}}, nil
}

func load(ctx context.Context) Settings {
	settings, err := Load(ctx)
	if err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "Slate can't read where images are stored, so it uses what it knows", "error", err)
	}

	return settings
}

func bucketInEnv(ctx context.Context) Bucket {
	disk, ok := config.From(ctx).Filesystems.Disks[bucket].(config.S3Disk)
	if !ok {
		return Bucket{}
	}

	return Bucket{
		Name: disk.Bucket, URL: disk.URL, Endpoint: disk.Endpoint, Region: disk.Region, PathStyle: disk.PathStyle,
		AccessKey: disk.Credentials.AccessKeyID, SecretKey: disk.Credentials.SecretAccessKey,
	}
}

// Same tells whether files that are in one are also in the other. Keys and the
// public address can change without that.
func (b Bucket) Same(other Bucket) bool {
	address := func(b Bucket) string {
		return strings.TrimSuffix(strings.TrimRight(b.Endpoint, "/"), "/"+b.Name)
	}

	return b.Name == other.Name && address(b) == address(other)
}

// EnvHasAnother says that the environment names another bucket than the one with
// the files. Versions that only know the environment would look there.
func (s Settings) EnvHasAnother(ctx context.Context) bool {
	env := bucketInEnv(ctx)

	return env.Name != "" && s.Bucket.Name != "" && !s.Bucket.Same(env)
}

// Open connects to the bucket.
func (b Bucket) Open(ctx context.Context) (*storage.Disk, error) {
	if b == bucketInEnv(ctx) {
		return storage.Use(bucket), nil
	}

	return storage.Build(ctx, config.S3Disk{
		Bucket: b.Name, URL: b.URL, Endpoint: b.Endpoint, Region: b.Region, PathStyle: b.PathStyle,
		Credentials: config.AWSCredentials{AccessKeyID: b.AccessKey, SecretAccessKey: b.SecretKey},
		// One that doesn't answer would otherwise hold up an upload forever...
		ConnectTimeout: 10 * time.Second, Timeout: time.Minute,
	})
}

// Disk opens the disk that a stored image or video names.
func Disk(ctx context.Context, name string) (*storage.Disk, error) {
	if name != bucket {
		return storage.Use(name), nil
	}

	return connect(ctx, load(ctx).Bucket)
}

func connect(ctx context.Context, b Bucket) (*storage.Disk, error) {
	if b.Name == "" {
		return nil, errors.New("this file is in a bucket, and Slate has no settings for one")
	}

	known := laravel.ServicesOf[*connection](ctx)
	known.mu.Lock()
	defer known.mu.Unlock()

	if known.disk == nil || known.bucket != b {
		disk, err := b.Open(ctx)
		if err != nil {
			return nil, err
		}
		known.disk, known.bucket = disk, b
	}

	return known.disk, nil
}

// Save changes where new images and videos go. It first tries the bucket, and
// makes sure that images which should be in it already are. An empty secret key
// keeps the one that is stored, because the form never shows it.
func Save(ctx context.Context, usesBucket bool, b Bucket) error {
	if !usesBucket {
		return replace(ctx, func(ctx context.Context) (Settings, error) {
			// Images that are still in the bucket have to be found there...
			now, err := readSettings(ctx)

			return Settings{Bucket: now.Bucket}, err
		})
	}

	now, err := readSettings(ctx)
	if err != nil {
		return err
	}

	if b, err = b.Checked(now.Bucket); err != nil {
		return err
	}

	disk, err := b.Open(ctx)
	if err != nil {
		return &Problem{"name", "Slate can't use these settings: " + strings.TrimPrefix(err.Error(), "storage: ") + "."}
	}

	if err := check(ctx, disk); err != nil {
		return &Problem{"storage", err.Error()}
	}

	return replace(ctx, func(ctx context.Context) (Settings, error) {
		return Settings{UsesBucket: true, Bucket: b}, holdsWhatIsStored(ctx, disk)
	})
}

// replace saves other settings while nobody records files, as Place.Record does.
func replace(ctx context.Context, choose func(ctx context.Context) (Settings, error)) error {
	defer laravel.ServicesOf[*connection](ctx).settings.Forget()

	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Exec(ctx, "select pg_advisory_xact_lock(hashtext('slate-storage'))"); err != nil {
			return err
		}

		settings, err := choose(ctx)
		if err != nil {
			return err
		}

		return save(ctx, settings)
	})
}

// Checked tidies up what someone filled in, and says what is wrong with it. An
// empty secret key stands for the one in now, which is what is saved.
func (b Bucket) Checked(now Bucket) (Bucket, error) {
	for _, field := range []*string{&b.Name, &b.URL, &b.Endpoint, &b.Region, &b.AccessKey, &b.SecretKey} {
		*field = strings.TrimSpace(*field)
	}
	b.URL, b.Endpoint = strings.TrimRight(b.URL, "/"), strings.TrimRight(b.Endpoint, "/")

	if b.Name == "" {
		return b, &Problem{"name", "Enter the name of the bucket."}
	}
	if b.URL != "" && !isAddress(b.URL) {
		return b, &Problem{"url", "Enter a full address, such as https://images.example.com."}
	}

	// Cloudflare shows the address with the bucket behind it...
	b.Endpoint = strings.TrimSuffix(b.Endpoint, "/"+b.Name)
	if b.Endpoint != "" && !isAddress(b.Endpoint) {
		return b, &Problem{"endpoint", "Enter a full address, such as https://nyc3.digitaloceanspaces.com."}
	}

	if b.Region == "" {
		b.Region = "us-east-1"
		if strings.HasSuffix(b.Endpoint, ".r2.cloudflarestorage.com") {
			b.Region = "auto"
		}
	}

	switch {
	case b.AccessKey == "" && b.SecretKey != "":
		return b, &Problem{"access_key", "Enter the access key that goes with this secret key."}
	case b.AccessKey != "" && b.SecretKey == "" && (b.AccessKey != now.AccessKey || now.SecretKey == ""):
		return b, &Problem{"secret_key", "Enter the secret key that goes with this access key."}
	case b.AccessKey != "" && b.SecretKey == "":
		b.SecretKey = now.SecretKey
	}

	return b, nil
}

func isAddress(text string) bool {
	u, err := url.Parse(text)

	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil && u.RawQuery+u.Fragment == ""
}

// holdsWhatIsStored refuses a bucket without the files that are supposed to be
// in it, as when staff change to another one. It looks at what changed last,
// because that is what a copy of the other bucket misses.
func holdsWhatIsStored(ctx context.Context, disk *storage.Disk) error {
	images, err := model.Query[models.StoredImage]().WhereEq("disk", bucket).OrderByDesc("updated_at").OrderByDesc("id").Limit(1).Get(ctx)
	if err != nil {
		return err
	}

	names := []string{}
	for _, image := range images {
		names = append(names, image.Path)
		for _, width := range image.Widths.V {
			names = append(names, resizedPath(image.Path, width))
		}
	}

	clips, err := model.Query[models.Video]().WhereEq("disk", bucket).WhereNe("path", "").OrderByDesc("updated_at").OrderByDesc("id").Limit(1).Pluck[string](ctx, "path")
	if err != nil {
		return err
	}

	for _, name := range append(names, clips...) {
		there, err := disk.Exists(ctx, name)
		if err != nil {
			return &Problem{"storage", "Slate can't read from the bucket: " + err.Error()}
		}
		if !there {
			return &Problem{"name", "Your images aren't in this bucket yet. Copy the products folder from the bucket you use now, and then save this again."}
		}
	}

	return nil
}

func save(ctx context.Context, s Settings) error {
	pathStyle := ""
	if s.Bucket.PathStyle {
		pathStyle = "true"
	}

	values := map[string]string{
		"name": s.Bucket.Name, "url": s.Bucket.URL, "endpoint": s.Bucket.Endpoint, "region": s.Bucket.Region, "path_style": pathStyle,
		"access_key": s.Bucket.AccessKey, "secret_key": s.Bucket.SecretKey,
	}
	_, _, err := model.UpdateOrCreate[models.ModuleInstall](ctx, db.Values{"module": Saved}, db.Values{
		"enabled": s.UsesBucket, "settings": crypt.NewEncrypted(values),
	})

	return err
}

// Files counts the images and videos that are on the server and in the bucket.
type Files struct {
	Server int `json:"server"`
	Bucket int `json:"bucket"`
}

func Count(ctx context.Context) (Files, error) {
	return db.SelectOne[Files](ctx, `
		select count(*) filter (where disk = ?) as server, count(*) filter (where disk = ?) as bucket
		from (select disk from stored_images union all select disk from videos) f`, server, bucket)
}
