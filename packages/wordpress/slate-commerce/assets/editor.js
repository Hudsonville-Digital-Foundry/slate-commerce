// WordPress brings everything this needs, so it is written without a build step.
(({ blocks, element, components, blockEditor, serverSideRender: Preview }, settings) => {
    const { createElement: el, useEffect, useState } = element;
    const { ComboboxControl, Disabled, PanelBody, RangeControl, SelectControl, TextControl, ToggleControl } =
        components;
    const { InspectorControls, useBlockProps } = blockEditor;

    const read = (path) => fetch(`${settings.url}/api/storefront${path}`).then((answer) => answer.json());

    /** Lets the merchant choose a product or collection by its name. */
    function Choose({ kind, label, help, value, onChange }) {
        const [search, setSearch] = useState('');
        const [found, setFound] = useState([]);

        useEffect(() => {
            if (!settings.url) {
                return;
            }

            const path =
                kind === 'product' ? `/products?per_page=20&search=${encodeURIComponent(search)}` : '/collections';
            let current = true;
            const wait = setTimeout(() => {
                read(path)
                    .then(
                        ({ data }) =>
                            current && setFound(data.map(({ handle, title }) => ({ value: handle, label: title }))),
                    )
                    .catch(() => undefined);
            }, 300);

            return () => {
                current = false;
                clearTimeout(wait);
            };
        }, [search]);

        const options =
            value && !found.some((option) => option.value === value) ? [{ value, label: value }, ...found] : found;

        return el(ComboboxControl, {
            label,
            help,
            value,
            options,
            onFilterValueChange: setSearch,
            onChange: (chosen) => onChange(chosen ?? ''),
            __next40pxDefaultSize: true,
            __nextHasNoMarginBottom: true,
        });
    }

    const text = (label, help) => (props) => el(TextControl, { label, help, ...props });
    const range = (label, min, max) => (props) => el(RangeControl, { label, min, max, ...props });
    const toggle =
        (label, help) =>
        ({ value, ...props }) =>
            el(ToggleControl, { label, help, checked: value, ...props });
    const select = (label, options) => (props) =>
        el(SelectControl, {
            label,
            options: Object.entries(options).map(([value, name]) => ({ value, label: name })),
            ...props,
        });

    const controls = {
        collection: (props) =>
            el(Choose, { kind: 'collection', label: 'Collection', help: 'Leave empty for all products.', ...props }),
        handle: (props) =>
            el(Choose, {
                kind: 'product',
                label: 'Product',
                help: 'Leave empty on the page that shows every product.',
                ...props,
            }),
        tag: text('Tag'),
        search: text('Words to search for'),
        sort: select('Order', {
            '': 'Featured',
            newest: 'Newest first',
            title: 'Name',
            price: 'Price, low to high',
            '-price': 'Price, high to low',
        }),
        limit: range('Products per page', 1, 100),
        columns: range('Columns', 1, 6),
        controls: toggle('Let shoppers search and sort', 'Also adds links to more pages.'),
        paginate: toggle('Link to more pages'),
        title: select('Product name', { auto: 'Automatic', show: 'Show', hide: 'Hide' }),
        reviews: select('Reviews', { auto: 'Automatic', show: 'Show', hide: 'Hide' }),
    };

    for (const [name, { options }] of Object.entries(settings.blocks)) {
        blocks.registerBlockType(name, {
            edit: ({ attributes, setAttributes }) =>
                el(
                    'div',
                    useBlockProps(),
                    options.length > 0 &&
                        el(
                            InspectorControls,
                            null,
                            el(
                                PanelBody,
                                { title: 'Settings' },
                                options.map((option) =>
                                    el(controls[option], {
                                        key: option,
                                        value: attributes[option],
                                        onChange: (value) => setAttributes({ [option]: value }),
                                        __next40pxDefaultSize: true,
                                        __nextHasNoMarginBottom: true,
                                    }),
                                ),
                            ),
                        ),
                    el(Disabled, null, el(Preview, { block: name, attributes, skipBlockSupportAttributes: true })),
                ),
            save: () => null,
        });
    }
})(window.wp, window.slateCommerceEditor);
