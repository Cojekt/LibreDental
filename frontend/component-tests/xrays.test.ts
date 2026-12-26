import { beforeEach, afterEach, expect, it, vi } from "vitest";
import { render, screen, fireEvent, waitFor, cleanup } from "@testing-library/svelte";
import PatientXRaysModal from "../src/views/charting/PatientXRaysModal.svelte";
import { testAuth } from "./auth.svelte";

const api = vi.hoisted(() => ({
  list: vi.fn(),
  save: vi.fn(),
  images: vi.fn(),
  del: vi.fn(),
}));

vi.mock("../src/stores/auth.svelte.js", async () => ({
  auth: (await import("./auth.svelte")).testAuth,
}));
vi.mock("@bindings/services/index.js", () => ({
  DocumentService: {
    ListPatientDocuments: api.list,
    SaveDocumentBase64: api.save,
    GetDocumentImagesBase64: api.images,
    DeleteDocument: api.del,
  },
}));
vi.mock("@bindings/domain/models.js", () => ({
  DocumentType: { DocumentTypeXRay: "xray" },
}));

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

// Let a resolved-but-stale response finish propagating through the component
// before asserting it was ignored. Microtask flushes are not enough.
const settle = () => new Promise((r) => setTimeout(r, 20));

// A controllable FileReader so a test can switch patients while a read is in flight.
class FakeFileReader {
  static instances: FakeFileReader[] = [];
  onload: ((ev: { target: { result: string } }) => void) | null = null;
  onerror: (() => void) | null = null;
  result: string | null = null;
  readAsDataURL() {
    FakeFileReader.instances.push(this);
  }
  emitLoad(dataUrl: string) {
    this.result = dataUrl;
    this.onload?.({ target: { result: dataUrl } });
  }
}

const doc = (id: string, name: string) => ({
  id,
  name,
  content_type: "image/jpeg",
  created_at: "2026-01-01T00:00:00Z",
});

beforeEach(() => {
  vi.clearAllMocks();
  testAuth.token = "session";
  FakeFileReader.instances = [];
  vi.stubGlobal("FileReader", FakeFileReader as unknown as typeof FileReader);
  api.list.mockResolvedValue([]);
  api.save.mockResolvedValue(undefined);
  api.images.mockResolvedValue({ image_urls: [], skipped_indexes: [], total_frames: 0 });
  api.del.mockResolvedValue(undefined);
});
afterEach(() => {
  vi.unstubAllGlobals();
  cleanup();
});

it("files an X-ray under the patient the upload started for, even after switching patients", async () => {
  const { rerender } = render(PatientXRaysModal, { showModal: true, patientId: "patient-a" });

  const fileInput = document.getElementById("xray-file") as HTMLInputElement;
  const file = new File(["data"], "bitewing.jpg", { type: "image/jpeg" });
  Object.defineProperty(fileInput, "files", { value: [file], configurable: true });
  await fireEvent.change(fileInput);

  const uploadButton = screen.getByRole("button", { name: "Upload Image" }) as HTMLButtonElement;
  await waitFor(() => expect(uploadButton.disabled).toBe(false));
  await fireEvent.submit(uploadButton.closest("form")!);
  expect(FakeFileReader.instances).toHaveLength(1);

  // Switch to another patient before the file read resolves.
  await rerender({ showModal: true, patientId: "patient-b" });

  FakeFileReader.instances[0].emitLoad("data:image/jpeg;base64,QUJD");

  await waitFor(() => expect(api.save).toHaveBeenCalled());
  expect(api.save).toHaveBeenCalledWith(
    "session",
    "patient-a",
    "bitewing.jpg",
    expect.any(String),
    "xray",
    "image/jpeg",
    "QUJD"
  );
  expect(api.save).not.toHaveBeenCalledWith(
    "session",
    "patient-b",
    expect.anything(),
    expect.anything(),
    expect.anything(),
    expect.anything(),
    expect.anything()
  );
});

it("ignores a stale X-ray list response from a previously selected patient", async () => {
  const defA = deferred<any[]>();
  const defB = deferred<any[]>();
  api.list.mockImplementation((_token: string, filter: { patient_id: string }) =>
    filter.patient_id === "patient-a" ? defA.promise : defB.promise
  );

  const { rerender } = render(PatientXRaysModal, { showModal: true, patientId: "patient-a" });
  // Let patient A's request actually start before switching, so the race is real.
  await waitFor(() =>
    expect(api.list).toHaveBeenCalledWith(
      "session",
      expect.objectContaining({ patient_id: "patient-a" })
    )
  );
  await rerender({ showModal: true, patientId: "patient-b" });
  await waitFor(() =>
    expect(api.list).toHaveBeenCalledWith(
      "session",
      expect.objectContaining({ patient_id: "patient-b" })
    )
  );

  defB.resolve([doc("b-doc", "B Panorex")]);
  await screen.findByText("B Panorex");

  // The earlier patient's request resolves late; it must not replace B's list.
  defA.resolve([doc("a-doc", "A Panorex")]);
  await settle();

  expect(screen.queryByText("A Panorex")).toBeNull();
  expect(screen.getByText("B Panorex")).toBeTruthy();
});

it("ignores a stale X-ray viewer response from a previously selected patient", async () => {
  api.list.mockImplementation((_token: string, filter: { patient_id: string }) =>
    filter.patient_id === "patient-a"
      ? Promise.resolve([doc("a-doc", "A Panorex")])
      : Promise.resolve([doc("b-doc", "B Panorex")])
  );
  const defImg = deferred<any>();
  api.images.mockReturnValue(defImg.promise);

  const { rerender } = render(PatientXRaysModal, { showModal: true, patientId: "patient-a" });
  await screen.findByText("A Panorex");

  await fireEvent.click(screen.getByRole("button", { name: /A Panorex/ }));
  await rerender({ showModal: true, patientId: "patient-b" });
  await screen.findByText("B Panorex");

  // The earlier patient's image resolves late; it must not populate B's viewer.
  defImg.resolve({
    image_urls: ["data:image/png;base64,AAAA"],
    skipped_indexes: [],
    total_frames: 1,
  });
  await settle();

  expect(screen.queryByRole("img")).toBeNull();
});

it("shows the last-opened document's image when two viewer requests overlap", async () => {
  api.list.mockResolvedValue([doc("doc-1", "First Scan"), doc("doc-2", "Second Scan")]);
  const def1 = deferred<any>();
  const def2 = deferred<any>();
  api.images.mockImplementation((_token: string, id: string) =>
    id === "doc-1" ? def1.promise : def2.promise
  );

  render(PatientXRaysModal, { showModal: true, patientId: "patient-a" });
  await screen.findByText("First Scan");

  // Open the first document, then the second before the first resolves.
  await fireEvent.click(screen.getByRole("button", { name: /First Scan/ }));
  await fireEvent.click(screen.getByRole("button", { name: /Second Scan/ }));

  // The second (latest) click resolves first and is shown.
  def2.resolve({
    image_urls: ["data:image/png;base64,Mg=="],
    skipped_indexes: [],
    total_frames: 1,
  });
  await waitFor(() => expect(screen.getByRole("img")).toHaveProperty("alt", "Second Scan"));

  // The first (earlier) click resolves late and must not replace the second's image.
  def1.resolve({
    image_urls: ["data:image/png;base64,MQ=="],
    skipped_indexes: [],
    total_frames: 1,
  });
  await settle();

  expect(screen.getByRole("img")).toHaveProperty("alt", "Second Scan");
});

it("clears a staged upload when the patient changes", async () => {
  api.list.mockResolvedValue([]);
  const { rerender } = render(PatientXRaysModal, { showModal: true, patientId: "patient-a" });

  const fileInput = document.getElementById("xray-file") as HTMLInputElement;
  const file = new File(["data"], "bitewing.jpg", { type: "image/jpeg" });
  Object.defineProperty(fileInput, "files", { value: [file], configurable: true });
  await fireEvent.change(fileInput);

  const uploadButton = screen.getByRole("button", { name: "Upload Image" }) as HTMLButtonElement;
  await waitFor(() => expect(uploadButton.disabled).toBe(false));

  await rerender({ showModal: true, patientId: "patient-b" });

  expect((screen.getByRole("button", { name: "Upload Image" }) as HTMLButtonElement).disabled).toBe(
    true
  );
  expect((document.getElementById("xray-name") as HTMLInputElement).value).toBe("");
});
