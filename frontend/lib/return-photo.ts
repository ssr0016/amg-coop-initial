import { returnPhotoMaxBytes, returnPhotoTypes } from "./models";

export async function readReturnPhoto(entry: FormDataEntryValue | null): Promise<string | undefined> {
  if (!(entry instanceof File) || !entry.name) return undefined;
  if (!returnPhotoTypes.includes(entry.type) || entry.size === 0 || entry.size > returnPhotoMaxBytes) {
    throw new Error("Choose a JPEG, PNG, WebP, or GIF photo up to 512 KB.");
  }
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error("The photo could not be read. Choose it again."));
    reader.onload = () => resolve(String(reader.result).split(",", 2)[1]);
    reader.readAsDataURL(entry);
  });
}
