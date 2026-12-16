import { returnPhotoMaxBytes, returnPhotoTypes } from "./models";

export async function readReturnPhoto(entry: FormDataEntryValue | null): Promise<string | undefined> {
  return readPhoto(entry, returnPhotoTypes, returnPhotoMaxBytes, "Choose a JPEG, PNG, WebP, or GIF photo up to 512 KB.");
}

export const paymentEvidenceTypes = ["image/jpeg", "image/png"];

export async function readPaymentEvidencePhoto(entry: FormDataEntryValue | null): Promise<string | undefined> {
  return readPhoto(entry, paymentEvidenceTypes, 5 * 1024 * 1024, "Choose a JPEG or PNG image up to 5 MB.");
}

function readPhoto(entry: FormDataEntryValue | null, types: readonly string[], maxBytes: number, validationMessage: string): Promise<string | undefined> {
  if (!(entry instanceof File) || !entry.name) return Promise.resolve(undefined);
  if (!types.includes(entry.type) || entry.size === 0 || entry.size > maxBytes) {
    return Promise.reject(new Error(validationMessage));
  }
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error("The photo could not be read. Choose it again."));
    reader.onload = () => resolve(String(reader.result).split(",", 2)[1]);
    reader.readAsDataURL(entry);
  });
}
