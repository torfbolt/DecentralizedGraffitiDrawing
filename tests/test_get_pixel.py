import configparser

import cv2
import numpy as np
import pytest

import getPixel


def write_setup(tmp_path, x_offset=0, y_offset=0, size=(4, 4)):
    h, w = size
    img = np.zeros((h, w, 4), dtype=np.uint8)
    img[:, :, 3] = 255
    img[0, 0] = [255, 255, 255, 255]
    img[1, 1] = [10, 20, 30, 255]
    img[2, 2, 3] = 0

    image_path = tmp_path / "test.png"
    assert cv2.imwrite(str(image_path), img)

    config = configparser.ConfigParser()
    config["GraffitiConfig"] = {
        "network": "mainnet",
        "XRes": str(w),
        "YRes": str(h),
        "ImagePath": str(image_path),
        "XOffset": str(x_offset),
        "YOffset": str(y_offset),
        "interpolation": "near",
    }
    config_path = tmp_path / "settings.ini"
    with open(config_path, "w") as f:
        config.write(f)
    return str(config_path)


@pytest.fixture
def setup(tmp_path):
    getPixel.init(write_setup(tmp_path))
    return getPixel


def test_init_loads_and_converts(setup):
    assert setup.img is not None
    assert setup.img.shape == (4, 4, 4)
    assert setup.x_offset == 0
    assert setup.y_offset == 0
    assert setup.transparent_pixels[2, 2]
    assert not setup.transparent_pixels[0, 0]
    assert setup.white_pixels[0, 0]
    assert not setup.white_pixels[1, 1]
    assert setup.static_draw[1, 1]


def test_offsets_clamped_to_wall(tmp_path):
    getPixel.init(write_setup(tmp_path, x_offset=5000, y_offset=5000, size=(100, 100)))
    assert getPixel.x_offset == 900
    assert getPixel.y_offset == 900


class FakeResponse:
    def __init__(self, payload, status=200):
        self._payload = payload
        self.status_code = status

    def json(self):
        return self._payload


def wall_payload(pixels):
    return {"data": [{"x": x, "y": y, "color": c} for x, y, c in pixels]}


def test_wall_data_marks_overdrawn(setup, monkeypatch):
    monkeypatch.setattr(
        "requests.get",
        lambda url: FakeResponse(wall_payload([(1, 1, "0a141e")])),
    )
    setup.getPixelWallData()

    assert setup.draw_pixels is not None
    assert setup.draw_pixels[1, 1]
    assert not setup.draw_pixels[0, 0]


def test_wall_data_white_matching_wall_skipped(setup, monkeypatch):
    monkeypatch.setattr(
        "requests.get",
        lambda url: FakeResponse(wall_payload([(0, 0, "ffffff")])),
    )
    setup.getPixelWallData()

    assert not setup.draw_pixels[0, 0]
    assert setup.draw_pixels[1, 1]


def test_wall_data_white_wrong_color_drawn(setup, monkeypatch):
    monkeypatch.setattr(
        "requests.get",
        lambda url: FakeResponse(wall_payload([(0, 0, "ff0000")])),
    )
    setup.getPixelWallData()

    assert setup.draw_pixels[0, 0]


def test_wall_data_outside_window_ignored(setup, monkeypatch):
    monkeypatch.setattr(
        "requests.get",
        lambda url: FakeResponse(wall_payload([(50, 50, "0a141e")])),
    )
    setup.getPixelWallData()

    assert np.array_equal(setup.draw_pixels, setup.static_draw)


def test_get_pixel_format(setup, monkeypatch):
    monkeypatch.setattr(
        "requests.get",
        lambda url: FakeResponse(wall_payload([])),
    )
    setup.getPixelWallData()
    np.random.seed(42)

    result = setup.getPixel()
    assert result.startswith("graffitiwall:")
    _, x, y, color = result.split(":")
    assert 0 <= int(x) < 4
    assert 0 <= int(y) < 4
    assert len(color) == 7 and color.startswith("#")


def test_get_pixel_all_done(setup):
    setup.draw_pixels = np.zeros((4, 4), dtype=bool)
    assert setup.getPixel() == "RocketPool"


def test_unknown_network(setup, monkeypatch):
    called = []
    monkeypatch.setattr("requests.get", lambda url: called.append(url))
    setup.cfg["network"] = "gnosis"
    setup.getPixelWallData()
    assert not called


def test_mainnet_url(setup, monkeypatch):
    urls = []
    monkeypatch.setattr(
        "requests.get",
        lambda url: (urls.append(url), FakeResponse(wall_payload([])))[1],
    )
    setup.getPixelWallData()
    assert urls == ["https://beaconcha.in/api/v1/graffitiwall"]


def test_pyrmont_url(setup, monkeypatch):
    urls = []
    monkeypatch.setattr(
        "requests.get",
        lambda url: (urls.append(url), FakeResponse(wall_payload([])))[1],
    )
    setup.cfg["network"] = "pyrmont"
    setup.getPixelWallData()
    assert urls == ["https://pyrmont.beaconcha.in/api/v1/graffitiwall"]