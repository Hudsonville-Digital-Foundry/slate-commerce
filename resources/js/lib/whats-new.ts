export interface Release {
    version: string;
    notes: Note[];
}

interface Note {
    title: string;
    text: string;
    /** The name of the guide about it, or empty. */
    guide: string;
}
