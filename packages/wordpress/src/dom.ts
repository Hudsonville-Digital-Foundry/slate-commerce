export function element<K extends keyof HTMLElementTagNameMap>(
    name: K,
    properties: Partial<HTMLElementTagNameMap[K]> = {},
    children: (Node | string)[] = [],
): HTMLElementTagNameMap[K] {
    const made = Object.assign(document.createElement(name), properties);
    made.append(...children);

    return made;
}

export function link(href: string, textContent: string) {
    return element('a', { href, textContent });
}

export function paragraph(...children: (Node | string)[]) {
    return element('p', {}, children);
}

export function alert(message: string) {
    const made = paragraph(message);
    made.setAttribute('role', 'alert');

    return made;
}

/** A button that looks like a link, with a name that says what it is about. */
export function textButton(textContent: string, about: string, onClick: (button: HTMLButtonElement) => void) {
    const made = element('button', { type: 'button', className: 'slate-link', textContent });
    made.setAttribute('aria-label', `${textContent}: ${about}`);
    made.addEventListener('click', () => onClick(made));

    return made;
}

/** Shows what came of something the shopper did. */
export function say(message: Element, text: string, wrong = false) {
    message.textContent = text;
    message.setAttribute('role', wrong ? 'alert' : 'status');
}

export function value(form: HTMLFormElement, name: string) {
    const given = new FormData(form).get(name);

    return typeof given === 'string' ? given.trim() : '';
}
