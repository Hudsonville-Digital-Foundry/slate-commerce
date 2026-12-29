// Finds what a lesson points at by the words that people see. A lesson that
// stops working after a change to a page fails in tests/e2e/practice.spec.ts.

type Name = string | RegExp;
export type Found = Element | null | undefined;

const isShown = (element: Element) => element.getClientRects().length > 0;
const says = (text: string | null | undefined, name: Name) =>
    typeof name === 'string' ? text?.trim() === name : name.test(text?.trim() ?? '');

export const openDialog = () => [...document.querySelectorAll('[role=dialog]:not(#admin-menu)')].at(-1) ?? null;

/** What is in the dialog that is open, or on the page. The guide itself doesn't count. */
const all = (selector: string) =>
    [...(openDialog() ?? document).querySelectorAll(selector)].filter(
        (element) => isShown(element) && !element.closest('[data-guide]'),
    );

export const button = (name: Name) =>
    all('button, a').find((element) => says(element.getAttribute('aria-label') ?? element.textContent, name));

export const field = (label: string) => {
    const named = all('input, select, textarea').find((element) => element.getAttribute('aria-label') === label);
    const text = all('label').find((element) => element.textContent?.trim().startsWith(label));

    return (named ?? (text && document.getElementById((text as HTMLLabelElement).htmlFor))) as
        | HTMLInputElement
        | HTMLSelectElement
        | undefined;
};

export const card = (title: string) =>
    all('[data-slot=card]').find((element) => says(element.querySelector('h2')?.textContent, title));

/** On a phone, the menu has to be opened first. */
const menuButton = () => [...document.querySelectorAll('#menu-button')].find(isShown);

export const menuLink = (label: string) =>
    [...document.querySelectorAll('#admin-menu a')].find((link) => isShown(link) && says(link.textContent, label)) ??
    menuButton();

export const menuItem = (href: string) =>
    [...document.querySelectorAll(`#admin-menu a[href="${href}"]`)].find(isShown) ?? menuButton();

export const shown = (selector: string) => all(selector)[0];
