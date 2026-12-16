import { PDFDocument, StandardFonts } from "pdf-lib";
import { formatCentavos, replacementMethodLabel, type Replacement, type ReturnItem } from "./returns";
import { orderCode, receiptDate, receiptPaymentMethod, type OrderReceipt } from "./receipts";

const pdfMoney = (cents: string) => formatCentavos(cents).replace("₱", "PHP ");

type OrderPDF = { kind: "receipt" | "refund"; receipt: OrderReceipt } |
  { kind: "replacement"; orderId: string; replacement: Replacement; items: ReturnItem[] };

export function receiptPDF(receipt: OrderReceipt, kind: "receipt" | "refund") {
  return makeOrderPDF({ kind, receipt });
}

export function replacementPDF(orderId: string, replacement: Replacement, items: ReturnItem[]) {
  return makeOrderPDF({ kind: "replacement", orderId, replacement, items });
}

export function downloadPDF(pdf: Blob, filename: string) {
  const url = URL.createObjectURL(pdf);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

async function makeOrderPDF(input: OrderPDF) {
  const pdf = await PDFDocument.create();
  const font = await pdf.embedFont(StandardFonts.Helvetica);
  const supported = new Set(font.getCharacterSet());
  const { kind } = input;
  const orderId = kind === "replacement" ? input.orderId : input.receipt.orderId;
  const title = kind === "replacement" ? "Replacement slip" : kind === "refund" ? "Refund confirmation" : "Payment receipt";
  const canvas = document.createElement("canvas");
  const context = canvas.getContext("2d");
  if (!context) throw new Error("Cannot render receipt text.");

  pdf.setTitle(`${title} - ${orderCode(orderId)}`);
  let page = pdf.addPage();
  let y = page.getHeight() - 48;
  const margin = 48;

  async function text(value: string, size = 11) {
    const clean = value.replace(/\s+/gu, " ").trim();
    const useFont = Array.from(clean).every((character) => supported.has(character.codePointAt(0)!));
    const width = (line: string) => {
      if (useFont) return font.widthOfTextAtSize(line, size);
      context!.font = `${size}px sans-serif`;
      return context!.measureText(line).width;
    };
    const maxWidth = page.getWidth() - 2 * margin;
    const lines: string[] = [];
    let line = "";
    for (const character of clean) {
      if (line && width(line + character) > maxWidth) {
        const space = line.lastIndexOf(" ");
        lines.push(space > 0 ? line.slice(0, space) : line);
        line = space > 0 ? line.slice(space + 1) : "";
      }
      line = (line + character).trimStart();
    }
    if (line) lines.push(line);
    for (const content of lines) {
      if (y < margin) {
        page = pdf.addPage();
        y = page.getHeight() - margin;
      }
      if (useFont) {
        page.drawText(content, { x: margin, y, size, font });
      } else {
        // The browser's font fallback preserves names outside the PDF base font.
        const imageWidth = Math.ceil(width(content)) + 4;
        const imageHeight = size * 2;
        canvas.width = imageWidth * 3;
        canvas.height = imageHeight * 3;
        context!.scale(3, 3);
        context!.font = `${size}px sans-serif`;
        context!.fillText(content, 1, size);
        const image = await pdf.embedPng(canvas.toDataURL());
        page.drawImage(image, { x: margin - 1, y: y - size, width: imageWidth, height: imageHeight });
      }
      y -= size + 6;
    }
  }

  await text(title, 22);
  await text(`Order: ${orderCode(orderId)}`);
  await text(`Order reference: ${orderId}`);
  if (input.kind === "replacement") {
    const { replacement, items } = input;
    await text(`Issued: ${receiptDate(replacement.issuedAt)} (PHT)`);
    await text(`Handoff: ${replacementMethodLabel[replacement.method]}`);
    if (replacement.details) await text(replacement.details);
    if (replacement.receivedAt) await text(`Receipt confirmed: ${receiptDate(replacement.receivedAt)} (PHT)`);
    y -= 10;
    await text("Replacement items", 15);
    for (const item of items) {
      if (item.approvedQuantity) await text(`${item.approvedQuantity} x ${item.name}`);
    }
    const bytes = await pdf.save();
    return new Blob([new Uint8Array(bytes)], { type: "application/pdf" });
  }

  const { receipt } = input;
  await text(`Seller: ${receipt.seller}`);
  await text(`Buyer: ${receipt.buyer}`);
  y -= 10;

  if (kind === "refund") {
    if (!receipt.refund) throw new Error("Refund is unavailable.");
    await text(`Refund paid: ${receiptDate(receipt.refund.paidAt)} (PHT)`);
    await text(`Amount refunded: ${pdfMoney(receipt.refund.amountCents)}`, 15);
  } else {
    await text(`Ordered: ${receiptDate(receipt.orderedAt)} (PHT)`);
    await text(`Payment collected: ${receiptDate(receipt.paidAt)} (PHT)`);
    await text(`Payment method: ${receiptPaymentMethod[receipt.paymentMethod]}`);
    y -= 10;
    await text("Items", 15);
    for (const item of receipt.items) {
      if (y < margin + 34) {
        page = pdf.addPage();
        y = page.getHeight() - margin;
      }
      await text(item.name);
      await text(`${item.quantity} x ${pdfMoney(item.unitCents)}  |  ${pdfMoney(item.lineCents)}`);
      y -= 5;
    }
    y -= 6;
    await text(`Total paid: ${pdfMoney(receipt.totalCents)}`, 15);
  }
  const bytes = await pdf.save();
  return new Blob([new Uint8Array(bytes)], { type: "application/pdf" });
}
