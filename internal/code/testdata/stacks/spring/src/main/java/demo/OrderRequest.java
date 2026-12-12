package demo;

import jakarta.validation.constraints.*;

public class BaseRequest {
    @NotBlank
    public String customer;
}

public class OrderRequest extends BaseRequest {
    @NotNull
    public Double total;

    public String note;
    // private String ignored;
}
